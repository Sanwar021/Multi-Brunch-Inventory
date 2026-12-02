package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type InventoryEngine struct {
	pool *pgxpool.Pool
}

func NewInventoryEngine(pool *pgxpool.Pool) *InventoryEngine {
	return &InventoryEngine{pool: pool}
}

type BalanceKey struct {
	OrganizationID    uuid.UUID
	BranchID          uuid.UUID
	WarehouseID       uuid.UUID
	StorageLocationID *uuid.UUID
	ProductID         uuid.UUID
	BatchID           *uuid.UUID
}

type LockedBalance struct {
	ID             uuid.UUID
	OnHandQty      decimal.Decimal
	ReservedQty    decimal.Decimal
	AvailableQty   decimal.Decimal
	IncomingQty    decimal.Decimal
	InTransitQty   decimal.Decimal
	QuarantinedQty decimal.Decimal
	DamagedQty     decimal.Decimal
	AvgUnitCost    decimal.Decimal
}

type LedgerMutation struct {
	Key             BalanceKey
	SKU             string
	TransactionType string
	BalanceBucket   string // ON_HAND, RESERVED, INCOMING, IN_TRANSIT, QUARANTINED, DAMAGED
	Delta           decimal.Decimal
	UnitCost        decimal.Decimal
	ReferenceType   string
	ReferenceID     *uuid.UUID
	ReferenceNumber string
	ReversalOfID    *uuid.UUID
	Reason          string
	IdempotencyKey  string
	CreatedBy       uuid.UUID
	// AllowBlockedBatch permits quarantine/recall/write-off/reversal operations on non-active or expired batches.
	AllowBlockedBatch bool
}

func uuidPtrStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// SortBalanceKeys orders keys deterministically so multi-row SELECT ... FOR UPDATE acquisitions avoid deadlocks.
func SortBalanceKeys(keys []BalanceKey) []BalanceKey {
	seen := make(map[string]bool, len(keys))
	out := make([]BalanceKey, 0, len(keys))
	for _, k := range keys {
		sig := strings.Join([]string{
			k.OrganizationID.String(),
			k.BranchID.String(),
			k.WarehouseID.String(),
			uuidPtrStr(k.StorageLocationID),
			k.ProductID.String(),
			uuidPtrStr(k.BatchID),
		}, "|")
		if !seen[sig] {
			seen[sig] = true
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.BranchID != b.BranchID {
			return a.BranchID.String() < b.BranchID.String()
		}
		if a.WarehouseID != b.WarehouseID {
			return a.WarehouseID.String() < b.WarehouseID.String()
		}
		if a.ProductID != b.ProductID {
			return a.ProductID.String() < b.ProductID.String()
		}
		if uuidPtrStr(a.StorageLocationID) != uuidPtrStr(b.StorageLocationID) {
			return uuidPtrStr(a.StorageLocationID) < uuidPtrStr(b.StorageLocationID)
		}
		return uuidPtrStr(a.BatchID) < uuidPtrStr(b.BatchID)
	})
	return out
}

func (e *InventoryEngine) EnsureAndLockBalanceTx(ctx context.Context, tx pgx.Tx, k BalanceKey) (*LockedBalance, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory_balances (organization_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (organization_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id) DO NOTHING
	`, k.OrganizationID, k.BranchID, k.WarehouseID, k.StorageLocationID, k.ProductID, k.BatchID); err != nil {
		return nil, err
	}

	var b LockedBalance
	err := tx.QueryRow(ctx, `
		SELECT id, on_hand_qty, reserved_qty, available_qty, incoming_qty, in_transit_qty, quarantined_qty, damaged_qty, avg_unit_cost
		FROM inventory_balances
		WHERE organization_id = $1
		  AND branch_id = $2
		  AND warehouse_id = $3
		  AND storage_location_id IS NOT DISTINCT FROM $4
		  AND product_id = $5
		  AND batch_id IS NOT DISTINCT FROM $6
		FOR UPDATE
	`, k.OrganizationID, k.BranchID, k.WarehouseID, k.StorageLocationID, k.ProductID, k.BatchID).Scan(
		&b.ID, &b.OnHandQty, &b.ReservedQty, &b.AvailableQty,
		&b.IncomingQty, &b.InTransitQty, &b.QuarantinedQty, &b.DamagedQty, &b.AvgUnitCost,
	)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// ApplyLedgerMutationTx atomically validates stock invariants, updates inventory_balances, and appends an immutable stock_ledger row.
func (e *InventoryEngine) ApplyLedgerMutationTx(ctx context.Context, tx pgx.Tx, m LedgerMutation) (*domain.StockLedgerEntry, error) {
	if m.Delta.IsZero() {
		return nil, domain.NewValidationError("ledger quantity change cannot be zero")
	}
	if m.UnitCost.IsNegative() {
		return nil, domain.NewValidationError("unit cost cannot be negative")
	}

	bal, err := e.EnsureAndLockBalanceTx(ctx, tx, m.Key)
	if err != nil {
		return nil, err
	}

	// Enforce batch status & expiry rules when consuming or reserving sellable on-hand stock.
	if m.Key.BatchID != nil && !m.AllowBlockedBatch {
		isConsumingSellable := (m.BalanceBucket == "ON_HAND" && m.Delta.IsNegative()) || (m.BalanceBucket == "RESERVED" && m.Delta.IsPositive())
		if isConsumingSellable {
			var bStatus string
			var expDate *time.Time
			var bNum string
			err := tx.QueryRow(ctx, `
				SELECT status, expiry_date, batch_number
				FROM inventory_batches
				WHERE id = $1
				FOR UPDATE
			`, *m.Key.BatchID).Scan(&bStatus, &expDate, &bNum)
			if err != nil {
				return nil, domain.NewNotFoundError("inventory batch")
			}
			if bStatus != "ACTIVE" {
				return nil, domain.NewConflictError(domain.CodeExpiredBatch, fmt.Sprintf("batch %s has status %s and cannot be allocated or issued", bNum, bStatus))
			}
			if expDate != nil {
				today := time.Now().UTC().Truncate(24 * time.Hour)
				exp := expDate.UTC().Truncate(24 * time.Hour)
				if exp.Before(today) {
					return nil, domain.NewConflictError(domain.CodeExpiredBatch, fmt.Sprintf("batch %s expired on %s and is blocked from normal allocation", bNum, exp.Format("2006-01-02")))
				}
			}
		}
	}

	newOnHand := bal.OnHandQty
	newReserved := bal.ReservedQty
	newIncoming := bal.IncomingQty
	newInTransit := bal.InTransitQty
	newQuarantined := bal.QuarantinedQty
	newDamaged := bal.DamagedQty
	newAvgCost := bal.AvgUnitCost
	var balanceAfter decimal.Decimal

	switch m.BalanceBucket {
	case "ON_HAND":
		newOnHand = bal.OnHandQty.Add(m.Delta)
		if newOnHand.IsNegative() {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("insufficient on-hand stock (current %s, requested change %s)", bal.OnHandQty.StringFixed(4), m.Delta.StringFixed(4)))
		}
		if newOnHand.LessThan(newReserved) {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("insufficient available stock: on-hand (%s) cannot fall below reserved (%s)", newOnHand.StringFixed(4), newReserved.StringFixed(4)))
		}
		if m.Delta.IsPositive() && m.UnitCost.IsPositive() {
			totalPrev := bal.OnHandQty.Mul(bal.AvgUnitCost)
			totalAdd := m.Delta.Mul(m.UnitCost)
			if newOnHand.IsPositive() {
				newAvgCost = totalPrev.Add(totalAdd).Div(newOnHand).Round(4)
			}
		}
		balanceAfter = newOnHand
	case "RESERVED":
		newReserved = bal.ReservedQty.Add(m.Delta)
		if newReserved.IsNegative() {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, "cannot release more than currently reserved quantity")
		}
		if newReserved.GreaterThan(newOnHand) {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("insufficient available stock to reserve (available %s, requested %s)", bal.AvailableQty.StringFixed(4), m.Delta.StringFixed(4)))
		}
		balanceAfter = newReserved
	case "INCOMING":
		newIncoming = bal.IncomingQty.Add(m.Delta)
		if newIncoming.IsNegative() {
			// Guard against subtle rounding mismatch if PO item received exceeds incoming projection; clamp only if invalid? No: strictly reject or validate!
			return nil, domain.NewConflictError(domain.CodeConflict, fmt.Sprintf("incoming quantity cannot become negative (current %s, delta %s)", bal.IncomingQty.StringFixed(4), m.Delta.StringFixed(4)))
		}
		balanceAfter = newIncoming
	case "IN_TRANSIT":
		newInTransit = bal.InTransitQty.Add(m.Delta)
		if newInTransit.IsNegative() {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("in-transit quantity cannot become negative (current %s, delta %s)", bal.InTransitQty.StringFixed(4), m.Delta.StringFixed(4)))
		}
		balanceAfter = newInTransit
	case "QUARANTINED":
		newQuarantined = bal.QuarantinedQty.Add(m.Delta)
		if newQuarantined.IsNegative() {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, "quarantined quantity cannot become negative")
		}
		balanceAfter = newQuarantined
	case "DAMAGED":
		newDamaged = bal.DamagedQty.Add(m.Delta)
		if newDamaged.IsNegative() {
			return nil, domain.NewConflictError(domain.CodeInsufficientStock, "damaged quantity cannot become negative")
		}
		balanceAfter = newDamaged
	default:
		return nil, domain.NewValidationError("unsupported balance bucket: " + m.BalanceBucket)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE inventory_balances
		SET on_hand_qty=$1, reserved_qty=$2, incoming_qty=$3, in_transit_qty=$4, quarantined_qty=$5, damaged_qty=$6, avg_unit_cost=$7
		WHERE id=$8
	`, newOnHand, newReserved, newIncoming, newInTransit, newQuarantined, newDamaged, newAvgCost, bal.ID); err != nil {
		return nil, err
	}

	sku := m.SKU
	if sku == "" {
		if err := tx.QueryRow(ctx, `SELECT sku FROM products WHERE id = $1`, m.Key.ProductID).Scan(&sku); err != nil {
			return nil, err
		}
	}

	txnNo, err := db.NextDocumentNumber(ctx, tx, m.Key.OrganizationID, "TXN", 6)
	if err != nil {
		return nil, err
	}

	effectiveCost := m.UnitCost
	if effectiveCost.IsZero() && bal.AvgUnitCost.IsPositive() {
		effectiveCost = bal.AvgUnitCost
	}
	totalCost := m.Delta.Mul(effectiveCost).Round(4)

	var entry domain.StockLedgerEntry
	err = tx.QueryRow(ctx, `
		INSERT INTO stock_ledger (
			transaction_number, organization_id, branch_id, warehouse_id, storage_location_id,
			product_id, sku, batch_id, transaction_type, balance_bucket,
			quantity_change, unit_cost, total_cost, balance_after,
			reference_type, reference_id, reference_number, reversal_of_id, reason, idempotency_key, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		RETURNING id, transaction_number, organization_id, branch_id, warehouse_id, storage_location_id,
			product_id, sku, batch_id, transaction_type, balance_bucket, quantity_change, unit_cost, total_cost, balance_after,
			reference_type, reference_id, reference_number, reversal_of_id, reason, idempotency_key, transaction_date, created_by, created_at
	`, txnNo, m.Key.OrganizationID, m.Key.BranchID, m.Key.WarehouseID, m.Key.StorageLocationID,
		m.Key.ProductID, sku, m.Key.BatchID, m.TransactionType, m.BalanceBucket,
		m.Delta, effectiveCost, totalCost, balanceAfter,
		m.ReferenceType, m.ReferenceID, m.ReferenceNumber, m.ReversalOfID, m.Reason, m.IdempotencyKey, m.CreatedBy,
	).Scan(
		&entry.ID, &entry.TransactionNumber, &entry.OrganizationID, &entry.BranchID, &entry.WarehouseID, &entry.StorageLocationID,
		&entry.ProductID, &entry.SKU, &entry.BatchID, &entry.TransactionType, &entry.BalanceBucket, &entry.QuantityChange,
		&entry.UnitCost, &entry.TotalCost, &entry.BalanceAfter,
		&entry.ReferenceType, &entry.ReferenceID, &entry.ReferenceNumber, &entry.ReversalOfID, &entry.Reason,
		&entry.IdempotencyKey, &entry.TransactionDate, &entry.CreatedBy, &entry.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Update depleted status on batch if all sellable & quarantined stock became zero
	if m.Key.BatchID != nil && m.BalanceBucket == "ON_HAND" && newOnHand.IsZero() && newQuarantined.IsZero() && newReserved.IsZero() {
		_, _ = tx.Exec(ctx, `
			UPDATE inventory_batches
			SET status = CASE WHEN status = 'ACTIVE' THEN 'DEPLETED' ELSE status END
			WHERE id = $1 AND NOT EXISTS (
				SELECT 1 FROM inventory_balances WHERE batch_id = $1 AND (on_hand_qty > 0 OR quarantined_qty > 0 OR in_transit_qty > 0)
			)
		`, *m.Key.BatchID)
	}

	return &entry, nil
}

// Queries

type BalanceFilter struct {
	OrganizationID uuid.UUID
	BranchID       *uuid.UUID
	WarehouseID    *uuid.UUID
	ProductID      *uuid.UUID
	LowStockOnly   bool
	NonZeroOnly    bool
	Pagination     domain.PaginationParams
}

func (e *InventoryEngine) ListBalances(ctx context.Context, auth *domain.AuthContext, f BalanceFilter) (domain.PageResult[domain.InventoryBalance], error) {
	f.Pagination.Normalize()
	if f.BranchID != nil && !auth.CanAccessBranch(*f.BranchID) {
		return domain.PageResult[domain.InventoryBalance]{}, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"ib.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("ib.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if f.BranchID != nil {
		where = append(where, fmt.Sprintf("ib.branch_id = $%d", idx))
		args = append(args, *f.BranchID)
		idx++
	}
	if f.WarehouseID != nil {
		where = append(where, fmt.Sprintf("ib.warehouse_id = $%d", idx))
		args = append(args, *f.WarehouseID)
		idx++
	}
	if f.ProductID != nil {
		where = append(where, fmt.Sprintf("ib.product_id = $%d", idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.NonZeroOnly {
		where = append(where, "(ib.on_hand_qty > 0 OR ib.reserved_qty > 0 OR ib.incoming_qty > 0 OR ib.in_transit_qty > 0 OR ib.quarantined_qty > 0 OR ib.damaged_qty > 0)")
	}
	if f.LowStockOnly {
		where = append(where, "p.reorder_point > 0 AND ib.available_qty <= p.reorder_point")
	}
	if f.Pagination.Search != "" {
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR p.sku ILIKE $%d OR COALESCE(b.batch_number,'') ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+f.Pagination.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := e.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM inventory_balances ib
		JOIN products p ON p.id = ib.product_id
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.InventoryBalance]{}, err
	}

	q := fmt.Sprintf(`
		SELECT ib.id, ib.organization_id, ib.branch_id, br.name, ib.warehouse_id, w.name,
			ib.storage_location_id, COALESCE(sl.code, ''),
			ib.product_id, p.sku, p.name, u.code,
			ib.batch_id, COALESCE(b.batch_number, ''), COALESCE(b.status, ''), b.expiry_date::text,
			ib.on_hand_qty, ib.reserved_qty, ib.available_qty,
			CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END AS effective_available_qty,
			ib.incoming_qty, ib.in_transit_qty, ib.quarantined_qty, ib.damaged_qty, ib.avg_unit_cost,
			(ib.on_hand_qty * ib.avg_unit_cost) AS stock_value,
			ib.updated_at
		FROM inventory_balances ib
		JOIN branches br ON br.id = ib.branch_id
		JOIN warehouses w ON w.id = ib.warehouse_id
		JOIN products p ON p.id = ib.product_id
		JOIN product_units u ON u.id = p.base_unit_id
		LEFT JOIN storage_locations sl ON sl.id = ib.storage_location_id
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE %s
		ORDER BY br.name ASC, w.name ASC, p.name ASC, b.expiry_date ASC NULLS LAST
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := e.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.InventoryBalance]{}, err
	}
	defer rows.Close()

	var items []domain.InventoryBalance
	for rows.Next() {
		var row domain.InventoryBalance
		if err := rows.Scan(
			&row.ID, &row.OrganizationID, &row.BranchID, &row.BranchName, &row.WarehouseID, &row.WarehouseName,
			&row.StorageLocationID, &row.LocationCode,
			&row.ProductID, &row.ProductSKU, &row.ProductName, &row.BaseUnitCode,
			&row.BatchID, &row.BatchNumber, &row.BatchStatus, &row.ExpiryDate,
			&row.OnHandQty, &row.ReservedQty, &row.AvailableQty, &row.EffectiveAvailQty,
			&row.IncomingQty, &row.InTransitQty, &row.QuarantinedQty, &row.DamagedQty, &row.AvgUnitCost,
			&row.StockValue, &row.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.InventoryBalance]{}, err
		}
		items = append(items, row)
	}
	return domain.NewPageResult(items, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}

type LedgerFilter struct {
	OrganizationID  uuid.UUID
	BranchID        *uuid.UUID
	WarehouseID     *uuid.UUID
	ProductID       *uuid.UUID
	BatchID         *uuid.UUID
	TransactionType string
	BalanceBucket   string
	DateFrom        *time.Time
	DateTo          *time.Time
	Pagination      domain.PaginationParams
}

func (e *InventoryEngine) ListLedger(ctx context.Context, auth *domain.AuthContext, f LedgerFilter) (domain.PageResult[domain.StockLedgerEntry], error) {
	f.Pagination.Normalize()
	if f.BranchID != nil && !auth.CanAccessBranch(*f.BranchID) {
		return domain.PageResult[domain.StockLedgerEntry]{}, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"sl.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("sl.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if f.BranchID != nil {
		where = append(where, fmt.Sprintf("sl.branch_id = $%d", idx))
		args = append(args, *f.BranchID)
		idx++
	}
	if f.WarehouseID != nil {
		where = append(where, fmt.Sprintf("sl.warehouse_id = $%d", idx))
		args = append(args, *f.WarehouseID)
		idx++
	}
	if f.ProductID != nil {
		where = append(where, fmt.Sprintf("sl.product_id = $%d", idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.BatchID != nil {
		where = append(where, fmt.Sprintf("sl.batch_id = $%d", idx))
		args = append(args, *f.BatchID)
		idx++
	}
	if f.TransactionType != "" {
		where = append(where, fmt.Sprintf("sl.transaction_type = $%d", idx))
		args = append(args, f.TransactionType)
		idx++
	}
	if f.BalanceBucket != "" {
		where = append(where, fmt.Sprintf("sl.balance_bucket = $%d", idx))
		args = append(args, f.BalanceBucket)
		idx++
	}
	if f.DateFrom != nil {
		where = append(where, fmt.Sprintf("sl.transaction_date >= $%d", idx))
		args = append(args, *f.DateFrom)
		idx++
	}
	if f.DateTo != nil {
		where = append(where, fmt.Sprintf("sl.transaction_date <= $%d", idx))
		args = append(args, *f.DateTo)
		idx++
	}
	if f.Pagination.Search != "" {
		where = append(where, fmt.Sprintf("(sl.transaction_number ILIKE $%d OR sl.sku ILIKE $%d OR p.name ILIKE $%d OR sl.reference_number ILIKE $%d OR COALESCE(b.batch_number,'') ILIKE $%d)", idx, idx, idx, idx, idx))
		args = append(args, "%"+f.Pagination.Search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := e.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM stock_ledger sl
		JOIN products p ON p.id = sl.product_id
		LEFT JOIN inventory_batches b ON b.id = sl.batch_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.StockLedgerEntry]{}, err
	}

	q := fmt.Sprintf(`
		SELECT sl.id, sl.transaction_number, sl.organization_id, sl.branch_id, br.name,
			sl.warehouse_id, w.name, sl.storage_location_id, sl.product_id, p.name, sl.sku,
			sl.batch_id, COALESCE(b.batch_number, ''), sl.transaction_type, sl.balance_bucket,
			sl.quantity_change, sl.unit_cost, sl.total_cost, sl.balance_after,
			sl.reference_type, sl.reference_id, sl.reference_number, sl.reversal_of_id,
			sl.reason, sl.idempotency_key, sl.transaction_date, sl.created_by, COALESCE(u.full_name, ''), sl.created_at
		FROM stock_ledger sl
		JOIN branches br ON br.id = sl.branch_id
		JOIN warehouses w ON w.id = sl.warehouse_id
		JOIN products p ON p.id = sl.product_id
		LEFT JOIN inventory_batches b ON b.id = sl.batch_id
		LEFT JOIN users u ON u.id = sl.created_by
		WHERE %s
		ORDER BY sl.created_at DESC, sl.transaction_number DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := e.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.StockLedgerEntry]{}, err
	}
	defer rows.Close()

	var items []domain.StockLedgerEntry
	for rows.Next() {
		var row domain.StockLedgerEntry
		if err := rows.Scan(
			&row.ID, &row.TransactionNumber, &row.OrganizationID, &row.BranchID, &row.BranchName,
			&row.WarehouseID, &row.WarehouseName, &row.StorageLocationID, &row.ProductID, &row.ProductName, &row.SKU,
			&row.BatchID, &row.BatchNumber, &row.TransactionType, &row.BalanceBucket,
			&row.QuantityChange, &row.UnitCost, &row.TotalCost, &row.BalanceAfter,
			&row.ReferenceType, &row.ReferenceID, &row.ReferenceNumber, &row.ReversalOfID,
			&row.Reason, &row.IdempotencyKey, &row.TransactionDate, &row.CreatedBy, &row.CreatedByName, &row.CreatedAt,
		); err != nil {
			return domain.PageResult[domain.StockLedgerEntry]{}, err
		}
		items = append(items, row)
	}
	return domain.NewPageResult(items, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}

// Reservations & Direct Stock Issue

type CreateReservationRequest struct {
	BranchID          uuid.UUID       `json:"branch_id" validate:"required"`
	WarehouseID       uuid.UUID       `json:"warehouse_id" validate:"required"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id" validate:"required"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	ReferenceType     string          `json:"reference_type"`
	ReferenceID       *uuid.UUID      `json:"reference_id"`
	ReferenceNumber   string          `json:"reference_number"`
	Quantity          decimal.Decimal `json:"quantity" validate:"required"`
	ExpiresAt         *time.Time      `json:"expires_at"`
	Notes             string          `json:"notes"`
}

func (e *InventoryEngine) CreateReservation(ctx context.Context, auth *domain.AuthContext, req CreateReservationRequest, idempotencyKey string) (*domain.StockReservation, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	if req.Quantity.LessThanOrEqual(decimal.Zero) {
		return nil, domain.NewValidationError("reservation quantity must be greater than zero")
	}
	if req.ReferenceType == "" {
		req.ReferenceType = "MANUAL"
	}

	reqHash := repository.HashPayload(req)
	var out domain.StockReservation
	err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "RESERVATION_CREATE", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			return nil
		}

		// Validate warehouse belongs to branch
		var whBranch uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2`, req.WarehouseID, auth.OrganizationID).Scan(&whBranch); err != nil {
			return domain.NewNotFoundError("warehouse")
		}
		if whBranch != req.BranchID {
			return domain.NewValidationError("warehouse does not belong to specified branch")
		}

		// If product is batch-tracked and batch_id omitted, auto-select active FEFO batch or reject if ambiguous
		batchID := req.BatchID
		if batchID == nil {
			var trackBatch bool
			if err := tx.QueryRow(ctx, `SELECT track_batch FROM products WHERE id = $1 AND organization_id = $2`, req.ProductID, auth.OrganizationID).Scan(&trackBatch); err != nil {
				return domain.NewNotFoundError("product")
			}
			if trackBatch {
				// Pick earliest-expiry active batch with sufficient available qty
				var chosen uuid.UUID
				err := tx.QueryRow(ctx, `
					SELECT ib.batch_id
					FROM inventory_balances ib
					JOIN inventory_batches b ON b.id = ib.batch_id
					WHERE ib.organization_id = $1 AND ib.branch_id = $2 AND ib.warehouse_id = $3
					  AND ib.storage_location_id IS NOT DISTINCT FROM $4
					  AND ib.product_id = $5
					  AND b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)
					  AND ib.available_qty >= $6
					ORDER BY b.expiry_date ASC NULLS LAST, b.created_at ASC
					LIMIT 1
					FOR UPDATE OF ib
				`, auth.OrganizationID, req.BranchID, req.WarehouseID, req.StorageLocationID, req.ProductID, req.Quantity).Scan(&chosen)
				if err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return domain.NewConflictError(domain.CodeInsufficientStock, "no active non-expired batch has sufficient available stock to reserve")
					}
					return err
				}
				batchID = &chosen
			}
		}

		resNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "RES", 5)
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO stock_reservations (
				organization_id, reservation_number, branch_id, warehouse_id, storage_location_id,
				product_id, batch_id, reference_type, reference_id, reference_number,
				quantity, status, expires_at, notes, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'ACTIVE',$12,$13,$14)
			RETURNING id, organization_id, reservation_number, branch_id, warehouse_id, storage_location_id,
				product_id, batch_id, reference_type, reference_id, reference_number,
				quantity, released_qty, status, expires_at, notes, created_by, created_at, updated_at
		`, auth.OrganizationID, resNo, req.BranchID, req.WarehouseID, req.StorageLocationID,
			req.ProductID, batchID, req.ReferenceType, req.ReferenceID, req.ReferenceNumber,
			req.Quantity, req.ExpiresAt, req.Notes, auth.UserID).Scan(
			&out.ID, &out.OrganizationID, &out.ReservationNumber, &out.BranchID, &out.WarehouseID, &out.StorageLocationID,
			&out.ProductID, &out.BatchID, &out.ReferenceType, &out.ReferenceID, &out.ReferenceNumber,
			&out.Quantity, &out.ReleasedQty, &out.Status, &out.ExpiresAt, &out.Notes, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt,
		)
		if err != nil {
			return err
		}
		out.RemainingQty = out.Quantity.Sub(out.ReleasedQty)

		if _, err := e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
			Key: BalanceKey{
				OrganizationID:    auth.OrganizationID,
				BranchID:          req.BranchID,
				WarehouseID:       req.WarehouseID,
				StorageLocationID: req.StorageLocationID,
				ProductID:         req.ProductID,
				BatchID:           batchID,
			},
			TransactionType: "RESERVATION",
			BalanceBucket:   "RESERVED",
			Delta:           req.Quantity,
			ReferenceType:   "RESERVATION",
			ReferenceID:     &out.ID,
			ReferenceNumber: resNo,
			Reason:          req.Notes,
			IdempotencyKey:  idempotencyKey,
			CreatedBy:       auth.UserID,
		}); err != nil {
			return err
		}

		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "RESERVE", "STOCK_RESERVATION", &out.ID, resNo, nil, out); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "RESERVATION_CREATE", idempotencyKey, reqHash, 201, out)
	})
	if err != nil {
		return nil, err
	}
	if out.ID == uuid.Nil && idempotencyKey != "" {
		// Replayed idempotent response: fetch by key/latest or return fetched
		return e.getLatestReservationByKey(ctx, auth.OrganizationID, req, idempotencyKey)
	}
	return e.GetReservation(ctx, auth, out.ID)
}

func (e *InventoryEngine) getLatestReservationByKey(ctx context.Context, orgID uuid.UUID, req CreateReservationRequest, _ string) (*domain.StockReservation, error) {
	var id uuid.UUID
	err := e.pool.QueryRow(ctx, `
		SELECT id FROM stock_reservations
		WHERE organization_id = $1 AND branch_id = $2 AND warehouse_id = $3 AND product_id = $4 AND quantity = $5
		ORDER BY created_at DESC LIMIT 1
	`, orgID, req.BranchID, req.WarehouseID, req.ProductID, req.Quantity).Scan(&id)
	if err != nil {
		return nil, err
	}
	var res domain.StockReservation
	err = e.pool.QueryRow(ctx, `
		SELECT id, organization_id, reservation_number, branch_id, warehouse_id, storage_location_id,
			product_id, batch_id, reference_type, reference_id, reference_number,
			quantity, released_qty, status, expires_at, notes, created_by, created_at, updated_at
		FROM stock_reservations WHERE id = $1
	`, id).Scan(
		&res.ID, &res.OrganizationID, &res.ReservationNumber, &res.BranchID, &res.WarehouseID, &res.StorageLocationID,
		&res.ProductID, &res.BatchID, &res.ReferenceType, &res.ReferenceID, &res.ReferenceNumber,
		&res.Quantity, &res.ReleasedQty, &res.Status, &res.ExpiresAt, &res.Notes, &res.CreatedBy, &res.CreatedAt, &res.UpdatedAt,
	)
	res.RemainingQty = res.Quantity.Sub(res.ReleasedQty)
	return &res, err
}

func (e *InventoryEngine) GetReservation(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.StockReservation, error) {
	var r domain.StockReservation
	err := e.pool.QueryRow(ctx, `
		SELECT sr.id, sr.organization_id, sr.reservation_number, sr.branch_id, br.name, sr.warehouse_id, w.name,
			sr.storage_location_id, sr.product_id, p.sku, p.name, sr.batch_id, COALESCE(b.batch_number, ''),
			sr.reference_type, sr.reference_id, sr.reference_number, sr.quantity, sr.released_qty,
			sr.status, sr.expires_at, sr.notes, sr.created_by, sr.created_at, sr.updated_at
		FROM stock_reservations sr
		JOIN branches br ON br.id = sr.branch_id
		JOIN warehouses w ON w.id = sr.warehouse_id
		JOIN products p ON p.id = sr.product_id
		LEFT JOIN inventory_batches b ON b.id = sr.batch_id
		WHERE sr.id = $1 AND sr.organization_id = $2
	`, id, auth.OrganizationID).Scan(
		&r.ID, &r.OrganizationID, &r.ReservationNumber, &r.BranchID, &r.BranchName, &r.WarehouseID, &r.WarehouseName,
		&r.StorageLocationID, &r.ProductID, &r.ProductSKU, &r.ProductName, &r.BatchID, &r.BatchNumber,
		&r.ReferenceType, &r.ReferenceID, &r.ReferenceNumber, &r.Quantity, &r.ReleasedQty,
		&r.Status, &r.ExpiresAt, &r.Notes, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("stock reservation")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(r.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	r.RemainingQty = r.Quantity.Sub(r.ReleasedQty)
	return &r, nil
}

func (e *InventoryEngine) ListReservations(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, status string, p domain.PaginationParams) (domain.PageResult[domain.StockReservation], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.StockReservation]{}, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"sr.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("sr.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("sr.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("sr.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := e.pool.QueryRow(ctx, "SELECT COUNT(*) FROM stock_reservations sr WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.StockReservation]{}, err
	}

	rows, err := e.pool.Query(ctx, fmt.Sprintf(`
		SELECT sr.id, sr.organization_id, sr.reservation_number, sr.branch_id, br.name, sr.warehouse_id, w.name,
			sr.storage_location_id, sr.product_id, p.sku, p.name, sr.batch_id, COALESCE(b.batch_number, ''),
			sr.reference_type, sr.reference_id, sr.reference_number, sr.quantity, sr.released_qty,
			sr.status, sr.expires_at, sr.notes, sr.created_by, sr.created_at, sr.updated_at
		FROM stock_reservations sr
		JOIN branches br ON br.id = sr.branch_id
		JOIN warehouses w ON w.id = sr.warehouse_id
		JOIN products p ON p.id = sr.product_id
		LEFT JOIN inventory_batches b ON b.id = sr.batch_id
		WHERE %s
		ORDER BY sr.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.StockReservation]{}, err
	}
	defer rows.Close()
	var list []domain.StockReservation
	for rows.Next() {
		var r domain.StockReservation
		if err := rows.Scan(
			&r.ID, &r.OrganizationID, &r.ReservationNumber, &r.BranchID, &r.BranchName, &r.WarehouseID, &r.WarehouseName,
			&r.StorageLocationID, &r.ProductID, &r.ProductSKU, &r.ProductName, &r.BatchID, &r.BatchNumber,
			&r.ReferenceType, &r.ReferenceID, &r.ReferenceNumber, &r.Quantity, &r.ReleasedQty,
			&r.Status, &r.ExpiresAt, &r.Notes, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.StockReservation]{}, err
		}
		r.RemainingQty = r.Quantity.Sub(r.ReleasedQty)
		list = append(list, r)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (e *InventoryEngine) ReleaseReservation(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, releaseQty *decimal.Decimal, fulfill bool) (*domain.StockReservation, error) {
	err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		var r domain.StockReservation
		err := tx.QueryRow(ctx, `
			SELECT id, organization_id, reservation_number, branch_id, warehouse_id, storage_location_id,
				product_id, batch_id, quantity, released_qty, status
			FROM stock_reservations
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, id, auth.OrganizationID).Scan(
			&r.ID, &r.OrganizationID, &r.ReservationNumber, &r.BranchID, &r.WarehouseID, &r.StorageLocationID,
			&r.ProductID, &r.BatchID, &r.Quantity, &r.ReleasedQty, &r.Status,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock reservation")
			}
			return err
		}
		if !auth.CanAccessBranch(r.BranchID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if r.Status != "ACTIVE" && r.Status != "PARTIALLY_RELEASED" {
			return domain.NewConflictError(domain.CodeInvalidState, "reservation is already closed with status "+r.Status)
		}

		remaining := r.Quantity.Sub(r.ReleasedQty)
		qty := remaining
		if releaseQty != nil {
			if releaseQty.LessThanOrEqual(decimal.Zero) || releaseQty.GreaterThan(remaining) {
				return domain.NewValidationError("release quantity must be > 0 and <= remaining reserved quantity")
			}
			qty = *releaseQty
		}

		key := BalanceKey{
			OrganizationID:    auth.OrganizationID,
			BranchID:          r.BranchID,
			WarehouseID:       r.WarehouseID,
			StorageLocationID: r.StorageLocationID,
			ProductID:         r.ProductID,
			BatchID:           r.BatchID,
		}

		if _, err := e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
			Key:             key,
			TransactionType: "RESERVATION_RELEASE",
			BalanceBucket:   "RESERVED",
			Delta:           qty.Neg(),
			ReferenceType:   "RESERVATION",
			ReferenceID:     &r.ID,
			ReferenceNumber: r.ReservationNumber,
			Reason:          "Reservation released",
			CreatedBy:       auth.UserID,
		}); err != nil {
			return err
		}

		if fulfill {
			if _, err := e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:             key,
				TransactionType: "STOCK_ISSUE",
				BalanceBucket:   "ON_HAND",
				Delta:           qty.Neg(),
				ReferenceType:   "RESERVATION",
				ReferenceID:     &r.ID,
				ReferenceNumber: r.ReservationNumber,
				Reason:          "Reservation fulfilled and stock issued",
				CreatedBy:       auth.UserID,
			}); err != nil {
				return err
			}
		}

		newReleased := r.ReleasedQty.Add(qty)
		newStatus := "PARTIALLY_RELEASED"
		if newReleased.Equal(r.Quantity) {
			if fulfill {
				newStatus = "FULFILLED"
			} else {
				newStatus = "RELEASED"
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_reservations SET released_qty = $1, status = $2 WHERE id = $3`, newReleased, newStatus, r.ID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &r.BranchID, newStatus, "STOCK_RESERVATION", &r.ID, r.ReservationNumber, r, map[string]any{"released_qty": newReleased, "status": newStatus})
	})
	if err != nil {
		return nil, err
	}
	return e.GetReservation(ctx, auth, id)
}

type IssueStockRequest struct {
	BranchID          uuid.UUID       `json:"branch_id" validate:"required"`
	WarehouseID       uuid.UUID       `json:"warehouse_id" validate:"required"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id" validate:"required"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	Quantity          decimal.Decimal `json:"quantity" validate:"required"`
	ReferenceNumber   string          `json:"reference_number"`
	Reason            string          `json:"reason" validate:"required"`
}

// IssueStock issues available stock (e.g., consumption/sale/dispatch) using FEFO when batch_id is omitted on batch-tracked SKUs.
func (e *InventoryEngine) IssueStock(ctx context.Context, auth *domain.AuthContext, req IssueStockRequest, idempotencyKey string) ([]domain.StockLedgerEntry, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	if req.Quantity.LessThanOrEqual(decimal.Zero) {
		return nil, domain.NewValidationError("issue quantity must be greater than zero")
	}

	reqHash := repository.HashPayload(req)
	var entries []domain.StockLedgerEntry
	err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "STOCK_ISSUE", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			return nil
		}

		var trackBatch bool
		var sku string
		if err := tx.QueryRow(ctx, `SELECT track_batch, sku FROM products WHERE id = $1 AND organization_id = $2`, req.ProductID, auth.OrganizationID).Scan(&trackBatch, &sku); err != nil {
			return domain.NewNotFoundError("product")
		}

		if req.BatchID != nil || !trackBatch {
			entry, err := e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key: BalanceKey{
					OrganizationID:    auth.OrganizationID,
					BranchID:          req.BranchID,
					WarehouseID:       req.WarehouseID,
					StorageLocationID: req.StorageLocationID,
					ProductID:         req.ProductID,
					BatchID:           req.BatchID,
				},
				SKU:             sku,
				TransactionType: "STOCK_ISSUE",
				BalanceBucket:   "ON_HAND",
				Delta:           req.Quantity.Neg(),
				ReferenceType:   "STOCK_ISSUE",
				ReferenceNumber: req.ReferenceNumber,
				Reason:          req.Reason,
				IdempotencyKey:  idempotencyKey,
				CreatedBy:       auth.UserID,
			})
			if err != nil {
				return err
			}
			entries = append(entries, *entry)
		} else {
			// FEFO split across active non-expired batches
			rows, err := tx.Query(ctx, `
				SELECT ib.batch_id, ib.available_qty
				FROM inventory_balances ib
				JOIN inventory_batches b ON b.id = ib.batch_id
				WHERE ib.organization_id = $1 AND ib.branch_id = $2 AND ib.warehouse_id = $3
				  AND ib.storage_location_id IS NOT DISTINCT FROM $4
				  AND ib.product_id = $5
				  AND b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)
				  AND ib.available_qty > 0
				ORDER BY b.expiry_date ASC NULLS LAST, b.created_at ASC, ib.batch_id ASC
				FOR UPDATE OF ib
			`, auth.OrganizationID, req.BranchID, req.WarehouseID, req.StorageLocationID, req.ProductID)
			if err != nil {
				return err
			}
			type alloc struct {
				batchID uuid.UUID
				avail   decimal.Decimal
			}
			var candidates []alloc
			for rows.Next() {
				var a alloc
				if err := rows.Scan(&a.batchID, &a.avail); err != nil {
					rows.Close()
					return err
				}
				candidates = append(candidates, a)
			}
			rows.Close()

			remaining := req.Quantity
			for _, c := range candidates {
				if remaining.LessThanOrEqual(decimal.Zero) {
					break
				}
				take := remaining
				if c.avail.LessThan(take) {
					take = c.avail
				}
				bid := c.batchID
				entry, err := e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID:    auth.OrganizationID,
						BranchID:          req.BranchID,
						WarehouseID:       req.WarehouseID,
						StorageLocationID: req.StorageLocationID,
						ProductID:         req.ProductID,
						BatchID:           &bid,
					},
					SKU:             sku,
					TransactionType: "STOCK_ISSUE",
					BalanceBucket:   "ON_HAND",
					Delta:           take.Neg(),
					ReferenceType:   "STOCK_ISSUE",
					ReferenceNumber: req.ReferenceNumber,
					Reason:          req.Reason,
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				})
				if err != nil {
					return err
				}
				entries = append(entries, *entry)
				remaining = remaining.Sub(take)
			}
			if remaining.IsPositive() {
				return domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("insufficient active non-expired stock to issue: short by %s", remaining.StringFixed(4)))
			}
		}

		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "STOCK_ISSUE", "INVENTORY", &req.ProductID, req.ReferenceNumber, nil, req); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "STOCK_ISSUE", idempotencyKey, reqHash, 200, entries)
	})
	return entries, err
}

// ReverseLedgerEntry creates a formal reversing ledger transaction without ever modifying the historical row.
func (e *InventoryEngine) ReverseLedgerEntry(ctx context.Context, auth *domain.AuthContext, ledgerID uuid.UUID, reason string) (*domain.StockLedgerEntry, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, domain.NewValidationError("a reason is required to reverse a ledger transaction")
	}
	var rev *domain.StockLedgerEntry
	err := db.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		var orig domain.StockLedgerEntry
		err := tx.QueryRow(ctx, `
			SELECT id, transaction_number, organization_id, branch_id, warehouse_id, storage_location_id,
				product_id, sku, batch_id, transaction_type, balance_bucket, quantity_change, unit_cost, reversal_of_id
			FROM stock_ledger
			WHERE id = $1 AND organization_id = $2
		`, ledgerID, auth.OrganizationID).Scan(
			&orig.ID, &orig.TransactionNumber, &orig.OrganizationID, &orig.BranchID, &orig.WarehouseID, &orig.StorageLocationID,
			&orig.ProductID, &orig.SKU, &orig.BatchID, &orig.TransactionType, &orig.BalanceBucket, &orig.QuantityChange, &orig.UnitCost, &orig.ReversalOfID,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock ledger entry")
			}
			return err
		}
		if !auth.CanAccessBranch(orig.BranchID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if orig.ReversalOfID != nil {
			return domain.NewValidationError("cannot reverse a reversal transaction")
		}
		var alreadyReversed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM stock_ledger WHERE reversal_of_id = $1)`, orig.ID).Scan(&alreadyReversed); err != nil {
			return err
		}
		if alreadyReversed {
			return domain.NewConflictError(domain.CodeConflict, "this ledger entry has already been reversed")
		}

		var errMut error
		rev, errMut = e.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
			Key: BalanceKey{
				OrganizationID:    orig.OrganizationID,
				BranchID:          orig.BranchID,
				WarehouseID:       orig.WarehouseID,
				StorageLocationID: orig.StorageLocationID,
				ProductID:         orig.ProductID,
				BatchID:           orig.BatchID,
			},
			SKU:               orig.SKU,
			TransactionType:   "REVERSAL",
			BalanceBucket:     orig.BalanceBucket,
			Delta:             orig.QuantityChange.Neg(),
			UnitCost:          orig.UnitCost,
			ReferenceType:     "REVERSAL",
			ReferenceID:       &orig.ID,
			ReferenceNumber:   orig.TransactionNumber,
			ReversalOfID:      &orig.ID,
			Reason:            reason,
			CreatedBy:         auth.UserID,
			AllowBlockedBatch: true,
		})
		if errMut != nil {
			return errMut
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &orig.BranchID, "REVERSE_LEDGER", "STOCK_LEDGER", &orig.ID, orig.TransactionNumber, orig, rev)
	})
	return rev, err
}

// Reconcile compares materialized inventory_balances against ledger-derived sums across all buckets.
func (e *InventoryEngine) Reconcile(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID) (*domain.ReconciliationReport, error) {
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"org_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	filterSQL := strings.Join(where, " AND ")

	q := fmt.Sprintf(`
		WITH ledger_agg AS (
			SELECT organization_id AS org_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'ON_HAND'), 0) AS on_hand_sum,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'RESERVED'), 0) AS reserved_sum,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'INCOMING'), 0) AS incoming_sum,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'IN_TRANSIT'), 0) AS in_transit_sum,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'QUARANTINED'), 0) AS quarantined_sum,
				COALESCE(SUM(quantity_change) FILTER (WHERE balance_bucket = 'DAMAGED'), 0) AS damaged_sum
			FROM stock_ledger
			GROUP BY organization_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id
		),
		bal_norm AS (
			SELECT id AS balance_id, organization_id AS org_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id,
				on_hand_qty, reserved_qty, incoming_qty, in_transit_qty, quarantined_qty, damaged_qty
			FROM inventory_balances
		),
		combined AS (
			SELECT
				COALESCE(b.balance_id, '00000000-0000-0000-0000-000000000000'::uuid) AS balance_id,
				COALESCE(b.org_id, l.org_id) AS org_id,
				COALESCE(b.branch_id, l.branch_id) AS branch_id,
				COALESCE(b.warehouse_id, l.warehouse_id) AS warehouse_id,
				COALESCE(b.product_id, l.product_id) AS product_id,
				COALESCE(b.batch_id, l.batch_id) AS batch_id,
				COALESCE(b.on_hand_qty, 0) AS bal_on_hand, COALESCE(l.on_hand_sum, 0) AS led_on_hand,
				COALESCE(b.reserved_qty, 0) AS bal_reserved, COALESCE(l.reserved_sum, 0) AS led_reserved,
				COALESCE(b.incoming_qty, 0) AS bal_incoming, COALESCE(l.incoming_sum, 0) AS led_incoming,
				COALESCE(b.in_transit_qty, 0) AS bal_in_transit, COALESCE(l.in_transit_sum, 0) AS led_in_transit,
				COALESCE(b.quarantined_qty, 0) AS bal_quarantined, COALESCE(l.quarantined_sum, 0) AS led_quarantined,
				COALESCE(b.damaged_qty, 0) AS bal_damaged, COALESCE(l.damaged_sum, 0) AS led_damaged
			FROM bal_norm b
			FULL OUTER JOIN ledger_agg l
				ON b.org_id = l.org_id
				AND b.branch_id = l.branch_id
				AND b.warehouse_id = l.warehouse_id
				AND b.storage_location_id IS NOT DISTINCT FROM l.storage_location_id
				AND b.product_id = l.product_id
				AND b.batch_id IS NOT DISTINCT FROM l.batch_id
		)
		SELECT c.balance_id, c.branch_id, br.name, c.warehouse_id, w.name, c.product_id, p.sku, p.name, c.batch_id, COALESCE(bt.batch_number, ''),
			c.bal_on_hand, c.led_on_hand,
			c.bal_reserved, c.led_reserved,
			c.bal_incoming, c.led_incoming,
			c.bal_in_transit, c.led_in_transit,
			c.bal_quarantined, c.led_quarantined,
			c.bal_damaged, c.led_damaged
		FROM combined c
		JOIN branches br ON br.id = c.branch_id
		JOIN warehouses w ON w.id = c.warehouse_id
		JOIN products p ON p.id = c.product_id
		LEFT JOIN inventory_batches bt ON bt.id = c.batch_id
		WHERE %s
	`, filterSQL)

	rows, err := e.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	report := &domain.ReconciliationReport{
		Consistent:    true,
		Discrepancies: []domain.ReconciliationRow{},
		CheckedAt:     time.Now().UTC(),
	}

	for rows.Next() {
		var balID, brID, whID, prodID uuid.UUID
		var batchID *uuid.UUID
		var brName, whName, sku, prodName, batchNum string
		var bOH, lOH, bRes, lRes, bInc, lInc, bTr, lTr, bQ, lQ, bDmg, lDmg decimal.Decimal
		if err := rows.Scan(
			&balID, &brID, &brName, &whID, &whName, &prodID, &sku, &prodName, &batchID, &batchNum,
			&bOH, &lOH, &bRes, &lRes, &bInc, &lInc, &bTr, &lTr, &bQ, &lQ, &bDmg, &lDmg,
		); err != nil {
			return nil, err
		}
		report.CheckedRows++

		buckets := []struct {
			name string
			bal  decimal.Decimal
			led  decimal.Decimal
		}{
			{"ON_HAND", bOH, lOH},
			{"RESERVED", bRes, lRes},
			{"INCOMING", bInc, lInc},
			{"IN_TRANSIT", bTr, lTr},
			{"QUARANTINED", bQ, lQ},
			{"DAMAGED", bDmg, lDmg},
		}
		for _, bk := range buckets {
			diff := bk.bal.Sub(bk.led)
			if !diff.IsZero() {
				report.Consistent = false
				report.DiscrepancyCount++
				report.Discrepancies = append(report.Discrepancies, domain.ReconciliationRow{
					BalanceID:      balID,
					BranchID:       brID,
					BranchName:     brName,
					WarehouseID:    whID,
					WarehouseName:  whName,
					ProductID:      prodID,
					ProductSKU:     sku,
					ProductName:    prodName,
					BatchID:        batchID,
					BatchNumber:    batchNum,
					Bucket:         bk.name,
					BalanceQty:     bk.bal,
					LedgerSumQty:   bk.led,
					DiscrepancyQty: diff,
					IsConsistent:   false,
				})
			}
		}
	}
	return report, rows.Err()
}
