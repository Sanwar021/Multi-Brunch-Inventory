package service

import (
	"context"
	"errors"
	"fmt"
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

type BatchService struct {
	pool   *pgxpool.Pool
	engine *InventoryEngine
}

func NewBatchService(pool *pgxpool.Pool, engine *InventoryEngine) *BatchService {
	return &BatchService{pool: pool, engine: engine}
}

type BatchFilter struct {
	OrganizationID uuid.UUID
	BranchID       *uuid.UUID
	WarehouseID    *uuid.UUID
	ProductID      *uuid.UUID
	Status         string
	ExpiringWithin *int
	ExpiredOnly    bool
	Pagination     domain.PaginationParams
}

func (s *BatchService) ListBatches(ctx context.Context, auth *domain.AuthContext, f BatchFilter) (domain.PageResult[domain.InventoryBatch], error) {
	f.Pagination.Normalize()
	if f.BranchID != nil && !auth.CanAccessBranch(*f.BranchID) {
		return domain.PageResult[domain.InventoryBatch]{}, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"b.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("b.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if f.BranchID != nil {
		where = append(where, fmt.Sprintf("b.branch_id = $%d", idx))
		args = append(args, *f.BranchID)
		idx++
	}
	if f.WarehouseID != nil {
		where = append(where, fmt.Sprintf("b.warehouse_id = $%d", idx))
		args = append(args, *f.WarehouseID)
		idx++
	}
	if f.ProductID != nil {
		where = append(where, fmt.Sprintf("b.product_id = $%d", idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.Status != "" {
		if f.Status == "EXPIRED" {
			where = append(where, "(b.status = 'EXPIRED' OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))")
		} else {
			where = append(where, fmt.Sprintf("b.status = $%d", idx))
			args = append(args, f.Status)
			idx++
		}
	}
	if f.ExpiredOnly {
		where = append(where, "(b.status = 'EXPIRED' OR (b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE))")
	}
	if f.ExpiringWithin != nil {
		where = append(where, fmt.Sprintf("b.expiry_date IS NOT NULL AND b.expiry_date >= CURRENT_DATE AND b.expiry_date <= CURRENT_DATE + $%d::int", idx))
		args = append(args, *f.ExpiringWithin)
		idx++
	}
	if f.Pagination.Search != "" {
		where = append(where, fmt.Sprintf("(b.batch_number ILIKE $%d OR p.name ILIKE $%d OR p.sku ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+f.Pagination.Search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM inventory_batches b
		JOIN products p ON p.id = b.product_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.InventoryBatch]{}, err
	}

	q := fmt.Sprintf(`
		SELECT b.id, b.organization_id, b.branch_id, br.name, b.warehouse_id, w.name,
			b.product_id, p.sku, p.name, b.supplier_id, COALESCE(sup.business_name, ''),
			b.grn_id, COALESCE(g.grn_number, ''), b.source_batch_id, b.batch_number,
			b.manufacturing_date::text, b.expiry_date::text,
			CASE WHEN b.expiry_date IS NOT NULL THEN (b.expiry_date - CURRENT_DATE) ELSE NULL END AS days_to_expiry,
			b.initial_qty,
			COALESCE(SUM(ib.on_hand_qty), 0),
			COALESCE(SUM(ib.reserved_qty), 0),
			COALESCE(SUM(CASE WHEN b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE) THEN ib.available_qty ELSE 0 END), 0),
			COALESCE(SUM(ib.quarantined_qty), 0),
			b.unit_cost,
			CASE WHEN b.status = 'ACTIVE' AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE THEN 'EXPIRED' ELSE b.status END AS effective_status,
			b.quarantine_reason, b.recall_reason, b.created_at, b.updated_at
		FROM inventory_batches b
		JOIN branches br ON br.id = b.branch_id
		JOIN warehouses w ON w.id = b.warehouse_id
		JOIN products p ON p.id = b.product_id
		LEFT JOIN suppliers sup ON sup.id = b.supplier_id
		LEFT JOIN goods_received_notes g ON g.id = b.grn_id
		LEFT JOIN inventory_balances ib ON ib.batch_id = b.id
		WHERE %s
		GROUP BY b.id, br.name, w.name, p.sku, p.name, sup.business_name, g.grn_number
		ORDER BY b.expiry_date ASC NULLS LAST, b.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.InventoryBatch]{}, err
	}
	defer rows.Close()

	var list []domain.InventoryBatch
	for rows.Next() {
		var row domain.InventoryBatch
		if err := rows.Scan(
			&row.ID, &row.OrganizationID, &row.BranchID, &row.BranchName, &row.WarehouseID, &row.WarehouseName,
			&row.ProductID, &row.ProductSKU, &row.ProductName, &row.SupplierID, &row.SupplierName,
			&row.GRNID, &row.GRNNumber, &row.SourceBatchID, &row.BatchNumber,
			&row.ManufacturingDate, &row.ExpiryDate, &row.DaysToExpiry,
			&row.InitialQty, &row.OnHandQty, &row.ReservedQty, &row.AvailableQty, &row.QuarantinedQty,
			&row.UnitCost, &row.Status, &row.QuarantineReason, &row.RecallReason, &row.CreatedAt, &row.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.InventoryBatch]{}, err
		}
		list = append(list, row)
	}
	return domain.NewPageResult(list, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}

func (s *BatchService) GetBatch(ctx context.Context, auth *domain.AuthContext, batchID uuid.UUID) (*domain.InventoryBatch, error) {
	var row domain.InventoryBatch
	err := s.pool.QueryRow(ctx, `
		SELECT b.id, b.organization_id, b.branch_id, br.name, b.warehouse_id, w.name,
			b.product_id, p.sku, p.name, b.supplier_id, COALESCE(sup.business_name, ''),
			b.grn_id, COALESCE(g.grn_number, ''), b.source_batch_id, b.batch_number,
			b.manufacturing_date::text, b.expiry_date::text,
			CASE WHEN b.expiry_date IS NOT NULL THEN (b.expiry_date - CURRENT_DATE) ELSE NULL END,
			b.initial_qty,
			COALESCE(SUM(ib.on_hand_qty), 0),
			COALESCE(SUM(ib.reserved_qty), 0),
			COALESCE(SUM(CASE WHEN b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE) THEN ib.available_qty ELSE 0 END), 0),
			COALESCE(SUM(ib.quarantined_qty), 0),
			b.unit_cost,
			CASE WHEN b.status = 'ACTIVE' AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE THEN 'EXPIRED' ELSE b.status END,
			b.quarantine_reason, b.recall_reason, b.created_at, b.updated_at
		FROM inventory_batches b
		JOIN branches br ON br.id = b.branch_id
		JOIN warehouses w ON w.id = b.warehouse_id
		JOIN products p ON p.id = b.product_id
		LEFT JOIN suppliers sup ON sup.id = b.supplier_id
		LEFT JOIN goods_received_notes g ON g.id = b.grn_id
		LEFT JOIN inventory_balances ib ON ib.batch_id = b.id
		WHERE b.id = $1 AND b.organization_id = $2
		GROUP BY b.id, br.name, w.name, p.sku, p.name, sup.business_name, g.grn_number
	`, batchID, auth.OrganizationID).Scan(
		&row.ID, &row.OrganizationID, &row.BranchID, &row.BranchName, &row.WarehouseID, &row.WarehouseName,
		&row.ProductID, &row.ProductSKU, &row.ProductName, &row.SupplierID, &row.SupplierName,
		&row.GRNID, &row.GRNNumber, &row.SourceBatchID, &row.BatchNumber,
		&row.ManufacturingDate, &row.ExpiryDate, &row.DaysToExpiry,
		&row.InitialQty, &row.OnHandQty, &row.ReservedQty, &row.AvailableQty, &row.QuarantinedQty,
		&row.UnitCost, &row.Status, &row.QuarantineReason, &row.RecallReason, &row.CreatedAt, &row.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("inventory batch")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(row.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	return &row, nil
}

func (s *BatchService) QuarantineOrRecall(ctx context.Context, auth *domain.AuthContext, batchID uuid.UUID, recall bool, reason string) (*domain.InventoryBatch, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, domain.NewValidationError("reason is required")
	}
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var orgID, brID, whID, prodID uuid.UUID
		var batchNum, status string
		var unitCost decimal.Decimal
		err := tx.QueryRow(ctx, `
			SELECT organization_id, branch_id, warehouse_id, product_id, batch_number, status, unit_cost
			FROM inventory_batches WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, batchID, auth.OrganizationID).Scan(&orgID, &brID, &whID, &prodID, &batchNum, &status, &unitCost)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("inventory batch")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status == "RECALLED" && recall {
			return domain.NewConflictError(domain.CodeInvalidState, "batch is already recalled")
		}
		if status == "QUARANTINED" && !recall {
			return domain.NewConflictError(domain.CodeInvalidState, "batch is already quarantined")
		}

		// Lock all balances for this batch deterministically
		rows, err := tx.Query(ctx, `
			SELECT id, storage_location_id, on_hand_qty, reserved_qty
			FROM inventory_balances
			WHERE batch_id = $1 AND on_hand_qty > 0
			ORDER BY id ASC
			FOR UPDATE
		`, batchID)
		if err != nil {
			return err
		}
		type balRow struct {
			id       uuid.UUID
			locID    *uuid.UUID
			onHand   decimal.Decimal
			reserved decimal.Decimal
		}
		var bals []balRow
		for rows.Next() {
			var b balRow
			if err := rows.Scan(&b.id, &b.locID, &b.onHand, &b.reserved); err != nil {
				rows.Close()
				return err
			}
			if b.reserved.IsPositive() {
				rows.Close()
				return domain.NewConflictError(domain.CodeConflict, "release active reservations on this batch before quarantining or recalling")
			}
			bals = append(bals, b)
		}
		rows.Close()

		newStatus := "QUARANTINED"
		action := "QUARANTINE_BATCH"
		if recall {
			newStatus = "RECALLED"
			action = "RECALL_BATCH"
		}

		if recall {
			if _, err := tx.Exec(ctx, `UPDATE inventory_batches SET status = 'RECALLED', recall_reason = $1 WHERE id = $2`, reason, batchID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE inventory_batches SET status = 'QUARANTINED', quarantine_reason = $1 WHERE id = $2`, reason, batchID); err != nil {
				return err
			}
		}

		for _, b := range bals {
			key := BalanceKey{
				OrganizationID:    orgID,
				BranchID:          brID,
				WarehouseID:       whID,
				StorageLocationID: b.locID,
				ProductID:         prodID,
				BatchID:           &batchID,
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:               key,
				TransactionType:   "QUARANTINE_OUT",
				BalanceBucket:     "ON_HAND",
				Delta:             b.onHand.Neg(),
				UnitCost:          unitCost,
				ReferenceType:     "BATCH",
				ReferenceID:       &batchID,
				ReferenceNumber:   batchNum,
				Reason:            reason,
				CreatedBy:         auth.UserID,
				AllowBlockedBatch: true,
			}); err != nil {
				return err
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:               key,
				TransactionType:   "QUARANTINE_IN",
				BalanceBucket:     "QUARANTINED",
				Delta:             b.onHand,
				UnitCost:          unitCost,
				ReferenceType:     "BATCH",
				ReferenceID:       &batchID,
				ReferenceNumber:   batchNum,
				Reason:            reason,
				CreatedBy:         auth.UserID,
				AllowBlockedBatch: true,
			}); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, action, "BATCH", &batchID, batchNum, map[string]string{"status": status}, map[string]string{"status": newStatus, "reason": reason})
	})
	if err != nil {
		return nil, err
	}
	return s.GetBatch(ctx, auth, batchID)
}

func (s *BatchService) ReleaseQuarantine(ctx context.Context, auth *domain.AuthContext, batchID uuid.UUID, reason string) (*domain.InventoryBatch, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var orgID, brID, whID, prodID uuid.UUID
		var batchNum, status string
		var expDate *time.Time
		var unitCost decimal.Decimal
		err := tx.QueryRow(ctx, `
			SELECT organization_id, branch_id, warehouse_id, product_id, batch_number, status, expiry_date, unit_cost
			FROM inventory_batches WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, batchID, auth.OrganizationID).Scan(&orgID, &brID, &whID, &prodID, &batchNum, &status, &expDate, &unitCost)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("inventory batch")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "QUARANTINED" {
			return domain.NewConflictError(domain.CodeInvalidState, "only QUARANTINED batches can be released")
		}
		if expDate != nil && expDate.UTC().Truncate(24*time.Hour).Before(time.Now().UTC().Truncate(24*time.Hour)) {
			return domain.NewConflictError(domain.CodeExpiredBatch, "cannot release expired batch back into active sellable stock")
		}

		rows, err := tx.Query(ctx, `
			SELECT storage_location_id, quarantined_qty
			FROM inventory_balances
			WHERE batch_id = $1 AND quarantined_qty > 0
			ORDER BY id ASC
			FOR UPDATE
		`, batchID)
		if err != nil {
			return err
		}
		type qRow struct {
			locID *uuid.UUID
			qty   decimal.Decimal
		}
		var qRows []qRow
		for rows.Next() {
			var q qRow
			if err := rows.Scan(&q.locID, &q.qty); err != nil {
				rows.Close()
				return err
			}
			qRows = append(qRows, q)
		}
		rows.Close()

		if _, err := tx.Exec(ctx, `UPDATE inventory_batches SET status = 'ACTIVE', quarantine_reason = '' WHERE id = $1`, batchID); err != nil {
			return err
		}

		for _, q := range qRows {
			key := BalanceKey{
				OrganizationID:    orgID,
				BranchID:          brID,
				WarehouseID:       whID,
				StorageLocationID: q.locID,
				ProductID:         prodID,
				BatchID:           &batchID,
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:               key,
				TransactionType:   "QUARANTINE_OUT",
				BalanceBucket:     "QUARANTINED",
				Delta:             q.qty.Neg(),
				UnitCost:          unitCost,
				ReferenceType:     "BATCH",
				ReferenceID:       &batchID,
				ReferenceNumber:   batchNum,
				Reason:            reason,
				CreatedBy:         auth.UserID,
				AllowBlockedBatch: true,
			}); err != nil {
				return err
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:               key,
				TransactionType:   "QUARANTINE_IN",
				BalanceBucket:     "ON_HAND",
				Delta:             q.qty,
				UnitCost:          unitCost,
				ReferenceType:     "BATCH",
				ReferenceID:       &batchID,
				ReferenceNumber:   batchNum,
				Reason:            reason,
				CreatedBy:         auth.UserID,
				AllowBlockedBatch: true,
			}); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "RELEASE_QUARANTINE", "BATCH", &batchID, batchNum, map[string]string{"status": status}, map[string]string{"status": "ACTIVE"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetBatch(ctx, auth, batchID)
}

func (s *BatchService) SweepExpired(ctx context.Context, auth *domain.AuthContext) (int64, error) {
	var count int64
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := `
			UPDATE inventory_batches
			SET status = 'EXPIRED'
			WHERE organization_id = $1 AND status = 'ACTIVE' AND expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE
		`
		args := []any{auth.OrganizationID}
		if !auth.AllBranchesAccess {
			q += ` AND branch_id = ANY($2)`
			args = append(args, auth.AllowedBranchIDs)
		}
		tag, err := tx.Exec(ctx, q, args...)
		if err != nil {
			return err
		}
		count = tag.RowsAffected()
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "SWEEP_EXPIRED_BATCHES", "BATCH", nil, "", nil, map[string]int64{"marked_expired": count})
	})
	return count, err
}

type ExpiryOverview struct {
	ExpiredCount       int                     `json:"expired_count"`
	ExpiredQty         decimal.Decimal         `json:"expired_qty"`
	ExpiredValue       decimal.Decimal         `json:"expired_value"`
	Expiring30Count    int                     `json:"expiring_30_count"`
	Expiring30Qty      decimal.Decimal         `json:"expiring_30_qty"`
	Expiring30Value    decimal.Decimal         `json:"expiring_30_value"`
	Expiring90Count    int                     `json:"expiring_90_count"`
	QuarantinedCount   int                     `json:"quarantined_count"`
	BranchBreakdown    []BranchExpirySummary   `json:"branch_breakdown"`
	UrgentBatches      []domain.InventoryBatch `json:"urgent_batches"`
}

type BranchExpirySummary struct {
	BranchID       uuid.UUID       `json:"branch_id"`
	BranchName     string          `json:"branch_name"`
	ExpiredCount   int             `json:"expired_count"`
	Expiring30     int             `json:"expiring_30_count"`
	AtRiskValue    decimal.Decimal `json:"at_risk_value"`
}

func (s *BatchService) GetExpiryOverview(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID) (*ExpiryOverview, error) {
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"b.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("b.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("b.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	ov := &ExpiryOverview{
		BranchBreakdown: []BranchExpirySummary{},
		UrgentBatches:   []domain.InventoryBatch{},
	}

	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		WITH batch_qty AS (
			SELECT b.id, b.branch_id, b.status, b.expiry_date, b.unit_cost,
				COALESCE(SUM(ib.on_hand_qty), 0) AS qty,
				COALESCE(SUM(ib.quarantined_qty), 0) AS q_qty
			FROM inventory_batches b
			LEFT JOIN inventory_balances ib ON ib.batch_id = b.id
			WHERE %s
			GROUP BY b.id
		)
		SELECT
			COUNT(*) FILTER (WHERE (status = 'EXPIRED' OR (expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)) AND qty > 0),
			COALESCE(SUM(qty) FILTER (WHERE (status = 'EXPIRED' OR (expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)) AND qty > 0), 0),
			COALESCE(SUM(qty * unit_cost) FILTER (WHERE (status = 'EXPIRED' OR (expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)) AND qty > 0), 0),
			COUNT(*) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 30 AND qty > 0),
			COALESCE(SUM(qty) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 30 AND qty > 0), 0),
			COALESCE(SUM(qty * unit_cost) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 30 AND qty > 0), 0),
			COUNT(*) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 90 AND qty > 0),
			COUNT(*) FILTER (WHERE status IN ('QUARANTINED','RECALLED') AND (q_qty > 0 OR qty > 0))
		FROM batch_qty
	`, whereSQL), args...).Scan(
		&ov.ExpiredCount, &ov.ExpiredQty, &ov.ExpiredValue,
		&ov.Expiring30Count, &ov.Expiring30Qty, &ov.Expiring30Value,
		&ov.Expiring90Count, &ov.QuarantinedCount,
	)

	bRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		WITH batch_qty AS (
			SELECT b.id, b.branch_id, br.name AS branch_name, b.status, b.expiry_date, b.unit_cost,
				COALESCE(SUM(ib.on_hand_qty), 0) AS qty
			FROM inventory_batches b
			JOIN branches br ON br.id = b.branch_id
			LEFT JOIN inventory_balances ib ON ib.batch_id = b.id
			WHERE %s
			GROUP BY b.id, br.name
		)
		SELECT branch_id, branch_name,
			COUNT(*) FILTER (WHERE (status = 'EXPIRED' OR (expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)) AND qty > 0),
			COUNT(*) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 30 AND qty > 0),
			COALESCE(SUM(qty * unit_cost) FILTER (WHERE expiry_date IS NOT NULL AND expiry_date <= CURRENT_DATE + 30 AND qty > 0), 0)
		FROM batch_qty
		GROUP BY branch_id, branch_name
		ORDER BY branch_name
	`, whereSQL), args...)
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var bs BranchExpirySummary
			if err := bRows.Scan(&bs.BranchID, &bs.BranchName, &bs.ExpiredCount, &bs.Expiring30, &bs.AtRiskValue); err == nil {
				ov.BranchBreakdown = append(ov.BranchBreakdown, bs)
			}
		}
	}

	days := 60
	urgentPage, err := s.ListBatches(ctx, auth, BatchFilter{
		OrganizationID: auth.OrganizationID,
		BranchID:       branchID,
		ExpiringWithin: &days,
		Pagination:     domain.PaginationParams{Page: 1, PageSize: 20},
	})
	if err == nil {
		ov.UrgentBatches = urgentPage.Items
	}
	return ov, nil
}

type FEFOAllocationItem struct {
	BatchID      uuid.UUID       `json:"batch_id"`
	BatchNumber  string          `json:"batch_number"`
	ExpiryDate   *string         `json:"expiry_date"`
	AvailableQty decimal.Decimal `json:"available_qty"`
	AllocatedQty decimal.Decimal `json:"allocated_qty"`
}

func (s *BatchService) SuggestFEFO(ctx context.Context, auth *domain.AuthContext, branchID, warehouseID, productID uuid.UUID, requestedQty decimal.Decimal) ([]FEFOAllocationItem, error) {
	if !auth.CanAccessBranch(branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT b.id, b.batch_number, b.expiry_date::text, SUM(ib.available_qty) AS avail
		FROM inventory_batches b
		JOIN inventory_balances ib ON ib.batch_id = b.id
		WHERE b.organization_id = $1 AND b.branch_id = $2 AND b.warehouse_id = $3 AND b.product_id = $4
		  AND b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)
		  AND ib.available_qty > 0
		GROUP BY b.id, b.batch_number, b.expiry_date, b.created_at
		ORDER BY b.expiry_date ASC NULLS LAST, b.created_at ASC
	`, auth.OrganizationID, branchID, warehouseID, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FEFOAllocationItem
	rem := requestedQty
	for rows.Next() {
		var item FEFOAllocationItem
		if err := rows.Scan(&item.BatchID, &item.BatchNumber, &item.ExpiryDate, &item.AvailableQty); err != nil {
			return nil, err
		}
		if requestedQty.IsPositive() {
			if rem.LessThanOrEqual(decimal.Zero) {
				break
			}
			alloc := rem
			if item.AvailableQty.LessThan(alloc) {
				alloc = item.AvailableQty
			}
			item.AllocatedQty = alloc
			rem = rem.Sub(alloc)
		} else {
			item.AllocatedQty = item.AvailableQty
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
