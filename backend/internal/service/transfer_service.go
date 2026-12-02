package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type TransferService struct {
	pool   *pgxpool.Pool
	engine *InventoryEngine
}

func NewTransferService(pool *pgxpool.Pool, engine *InventoryEngine) *TransferService {
	return &TransferService{pool: pool, engine: engine}
}

type TransferItemInput struct {
	ProductID               uuid.UUID       `json:"product_id" validate:"required"`
	SourceBatchID           *uuid.UUID      `json:"source_batch_id"`
	SourceStorageLocationID *uuid.UUID      `json:"source_storage_location_id"`
	DestStorageLocationID   *uuid.UUID      `json:"dest_storage_location_id"`
	RequestedQty            decimal.Decimal `json:"requested_qty" validate:"required"`
	Notes                   string          `json:"notes"`
}

type CreateTransferRequest struct {
	SourceBranchID         uuid.UUID           `json:"source_branch_id" validate:"required"`
	SourceWarehouseID      uuid.UUID           `json:"source_warehouse_id" validate:"required"`
	DestinationBranchID    uuid.UUID           `json:"destination_branch_id" validate:"required"`
	DestinationWarehouseID uuid.UUID           `json:"destination_warehouse_id" validate:"required"`
	Notes                  string              `json:"notes"`
	Items                  []TransferItemInput `json:"items" validate:"required,min=1,dive"`
}

type DispatchTransferRequest struct {
	DispatchReference string `json:"dispatch_reference"`
	Notes             string `json:"notes"`
}

type ReceiveTransferItemInput struct {
	TransferItemID uuid.UUID       `json:"transfer_item_id" validate:"required"`
	AcceptedQty    decimal.Decimal `json:"accepted_qty"`
	DamagedQty     decimal.Decimal `json:"damaged_qty"`
	ShortageQty    decimal.Decimal `json:"shortage_qty"`
	Notes          string          `json:"notes"`
}

type ReceiveTransferRequest struct {
	DiscrepancyNotes string                     `json:"discrepancy_notes"`
	Items            []ReceiveTransferItemInput `json:"items" validate:"required,min=1,dive"`
}

func (s *TransferService) ListTransfers(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, status string, p domain.PaginationParams) (domain.PageResult[domain.StockTransfer], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.StockTransfer]{}, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"st.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("(st.source_branch_id = ANY($%d) OR st.destination_branch_id = ANY($%d))", idx, idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("(st.source_branch_id = $%d OR st.destination_branch_id = $%d)", idx, idx))
		args = append(args, *branchID)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("st.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	if p.Search != "" {
		where = append(where, fmt.Sprintf("(st.transfer_number ILIKE $%d OR sb.name ILIKE $%d OR db.name ILIKE $%d OR st.dispatch_reference ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+p.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM stock_transfers st
		JOIN branches sb ON sb.id = st.source_branch_id
		JOIN branches db ON db.id = st.destination_branch_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.StockTransfer]{}, err
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT st.id, st.organization_id, st.transfer_number,
			st.source_branch_id, sb.name, st.source_warehouse_id, sw.name,
			st.destination_branch_id, db.name, st.destination_warehouse_id, dw.name,
			st.status, st.notes, st.dispatch_reference, st.discrepancy_notes, st.rejection_reason, st.cancellation_reason,
			st.created_by, COALESCE(cu.full_name,''), st.approved_by, st.approved_at,
			st.dispatched_by, st.dispatched_at, st.received_by, st.received_at, st.closed_by, st.closed_at,
			st.created_at, st.updated_at
		FROM stock_transfers st
		JOIN branches sb ON sb.id = st.source_branch_id
		JOIN warehouses sw ON sw.id = st.source_warehouse_id
		JOIN branches db ON db.id = st.destination_branch_id
		JOIN warehouses dw ON dw.id = st.destination_warehouse_id
		LEFT JOIN users cu ON cu.id = st.created_by
		WHERE %s
		ORDER BY st.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.StockTransfer]{}, err
	}
	defer rows.Close()

	var list []domain.StockTransfer
	for rows.Next() {
		var t domain.StockTransfer
		if err := rows.Scan(
			&t.ID, &t.OrganizationID, &t.TransferNumber,
			&t.SourceBranchID, &t.SourceBranchName, &t.SourceWarehouseID, &t.SourceWarehouseName,
			&t.DestinationBranchID, &t.DestinationBranchName, &t.DestinationWarehouseID, &t.DestinationWarehouseName,
			&t.Status, &t.Notes, &t.DispatchReference, &t.DiscrepancyNotes, &t.RejectionReason, &t.CancellationReason,
			&t.CreatedBy, &t.CreatedByName, &t.ApprovedBy, &t.ApprovedAt,
			&t.DispatchedBy, &t.DispatchedAt, &t.ReceivedBy, &t.ReceivedAt, &t.ClosedBy, &t.ClosedAt,
			&t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.StockTransfer]{}, err
		}
		list = append(list, t)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (s *TransferService) GetTransfer(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.StockTransfer, error) {
	var t domain.StockTransfer
	err := s.pool.QueryRow(ctx, `
		SELECT st.id, st.organization_id, st.transfer_number,
			st.source_branch_id, sb.name, st.source_warehouse_id, sw.name,
			st.destination_branch_id, db.name, st.destination_warehouse_id, dw.name,
			st.status, st.notes, st.dispatch_reference, st.discrepancy_notes, st.rejection_reason, st.cancellation_reason,
			st.created_by, COALESCE(cu.full_name,''), st.approved_by, st.approved_at,
			st.dispatched_by, st.dispatched_at, st.received_by, st.received_at, st.closed_by, st.closed_at,
			st.created_at, st.updated_at
		FROM stock_transfers st
		JOIN branches sb ON sb.id = st.source_branch_id
		JOIN warehouses sw ON sw.id = st.source_warehouse_id
		JOIN branches db ON db.id = st.destination_branch_id
		JOIN warehouses dw ON dw.id = st.destination_warehouse_id
		LEFT JOIN users cu ON cu.id = st.created_by
		WHERE st.id = $1 AND st.organization_id = $2
	`, id, auth.OrganizationID).Scan(
		&t.ID, &t.OrganizationID, &t.TransferNumber,
		&t.SourceBranchID, &t.SourceBranchName, &t.SourceWarehouseID, &t.SourceWarehouseName,
		&t.DestinationBranchID, &t.DestinationBranchName, &t.DestinationWarehouseID, &t.DestinationWarehouseName,
		&t.Status, &t.Notes, &t.DispatchReference, &t.DiscrepancyNotes, &t.RejectionReason, &t.CancellationReason,
		&t.CreatedBy, &t.CreatedByName, &t.ApprovedBy, &t.ApprovedAt,
		&t.DispatchedBy, &t.DispatchedAt, &t.ReceivedBy, &t.ReceivedAt, &t.ClosedBy, &t.ClosedAt,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("stock transfer")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(t.SourceBranchID) && !auth.CanAccessBranch(t.DestinationBranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this transfer's branches")
	}

	rows, err := s.pool.Query(ctx, `
		SELECT ti.id, ti.transfer_id, ti.product_id, p.sku, p.name,
			ti.source_batch_id, COALESCE(b.batch_number,''), b.expiry_date::text,
			ti.source_storage_location_id, ti.dest_storage_location_id,
			ti.requested_qty, ti.dispatched_qty, ti.received_qty, ti.damaged_qty, ti.shortage_qty,
			GREATEST(0, ti.dispatched_qty - ti.received_qty - ti.damaged_qty - ti.shortage_qty),
			ti.unit_cost, ti.notes
		FROM stock_transfer_items ti
		JOIN products p ON p.id = ti.product_id
		LEFT JOIN inventory_batches b ON b.id = ti.source_batch_id
		WHERE ti.transfer_id = $1
		ORDER BY ti.id ASC
	`, t.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t.Items = []domain.StockTransferItem{}
	for rows.Next() {
		var it domain.StockTransferItem
		if err := rows.Scan(
			&it.ID, &it.TransferID, &it.ProductID, &it.ProductSKU, &it.ProductName,
			&it.SourceBatchID, &it.BatchNumber, &it.ExpiryDate,
			&it.SourceStorageLocationID, &it.DestStorageLocationID,
			&it.RequestedQty, &it.DispatchedQty, &it.ReceivedQty, &it.DamagedQty, &it.ShortageQty,
			&it.RemainingInTransitQty, &it.UnitCost, &it.Notes,
		); err != nil {
			return nil, err
		}
		t.Items = append(t.Items, it)
	}
	return &t, rows.Err()
}

func (s *TransferService) CreateTransfer(ctx context.Context, auth *domain.AuthContext, req CreateTransferRequest) (*domain.StockTransfer, error) {
	if !auth.CanAccessBranch(req.SourceBranchID) && !auth.CanAccessBranch(req.DestinationBranchID) {
		return nil, domain.NewForbiddenError("you do not have access to either branch on this transfer")
	}
	if req.SourceWarehouseID == req.DestinationWarehouseID {
		return nil, domain.NewValidationError("source and destination warehouses must be different")
	}

	var transferID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var sBr, dBr uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, req.SourceWarehouseID, auth.OrganizationID).Scan(&sBr); err != nil || sBr != req.SourceBranchID {
			return domain.NewValidationError("invalid source warehouse for source branch")
		}
		if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, req.DestinationWarehouseID, auth.OrganizationID).Scan(&dBr); err != nil || dBr != req.DestinationBranchID {
			return domain.NewValidationError("invalid destination warehouse for destination branch")
		}

		trNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "TRF", 4)
		if err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO stock_transfers (
				organization_id, transfer_number, source_branch_id, source_warehouse_id,
				destination_branch_id, destination_warehouse_id, status, notes, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,'DRAFT',$7,$8)
			RETURNING id
		`, auth.OrganizationID, trNo, req.SourceBranchID, req.SourceWarehouseID,
			req.DestinationBranchID, req.DestinationWarehouseID, req.Notes, auth.UserID).Scan(&transferID); err != nil {
			return err
		}

		for _, item := range req.Items {
			if item.RequestedQty.LessThanOrEqual(decimal.Zero) {
				return domain.NewValidationError("requested_qty must be greater than zero")
			}
			var trackBatch bool
			var sku string
			var purchasePrice decimal.Decimal
			if err := tx.QueryRow(ctx, `SELECT track_batch, sku, purchase_price FROM products WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, item.ProductID, auth.OrganizationID).Scan(&trackBatch, &sku, &purchasePrice); err != nil {
				return domain.NewNotFoundError("active product")
			}
			if trackBatch && item.SourceBatchID == nil {
				return domain.NewValidationError(fmt.Sprintf("SKU %s is batch-tracked; select a specific source batch", sku))
			}

			// Verify available source balance upfront
			var avail decimal.Decimal
			var avgCost decimal.Decimal
			err := tx.QueryRow(ctx, `
				SELECT COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0),
					COALESCE(MAX(ib.avg_unit_cost), 0)
				FROM inventory_balances ib
				LEFT JOIN inventory_batches b ON b.id = ib.batch_id
				WHERE ib.organization_id = $1 AND ib.branch_id = $2 AND ib.warehouse_id = $3
				  AND ib.storage_location_id IS NOT DISTINCT FROM $4
				  AND ib.product_id = $5 AND ib.batch_id IS NOT DISTINCT FROM $6
			`, auth.OrganizationID, req.SourceBranchID, req.SourceWarehouseID, item.SourceStorageLocationID, item.ProductID, item.SourceBatchID).Scan(&avail, &avgCost)
			if err != nil {
				return err
			}
			if avail.LessThan(item.RequestedQty) {
				return domain.NewConflictError(domain.CodeInsufficientStock, fmt.Sprintf("SKU %s: available stock (%s) is less than requested transfer quantity (%s)", sku, avail.StringFixed(2), item.RequestedQty.StringFixed(2)))
			}
			if avgCost.IsZero() {
				avgCost = purchasePrice
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_transfer_items (
					transfer_id, product_id, source_batch_id, source_storage_location_id, dest_storage_location_id,
					requested_qty, unit_cost, notes
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			`, transferID, item.ProductID, item.SourceBatchID, item.SourceStorageLocationID, item.DestStorageLocationID,
				item.RequestedQty, avgCost, item.Notes); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.SourceBranchID, "CREATE", "STOCK_TRANSFER", &transferID, trNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, auth, transferID)
}

func (s *TransferService) TransitionTransfer(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, action, reason string) (*domain.StockTransfer, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, trNo string
		var sBr, dBr uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, transfer_number, source_branch_id, destination_branch_id FROM stock_transfers WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, auth.OrganizationID).Scan(&status, &trNo, &sBr, &dBr); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock transfer")
			}
			return err
		}
		if !auth.CanAccessBranch(sBr) && !auth.CanAccessBranch(dBr) {
			return domain.NewForbiddenError("you do not have access to this transfer")
		}

		switch action {
		case "SUBMIT":
			if status != "DRAFT" {
				return domain.NewConflictError(domain.CodeInvalidState, "only DRAFT transfers can be submitted")
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_transfers SET status='SUBMITTED', submitted_by=$1, submitted_at=NOW() WHERE id=$2`, auth.UserID, id); err != nil {
				return err
			}
		case "APPROVE":
			if status != "SUBMITTED" {
				return domain.NewConflictError(domain.CodeInvalidState, "only SUBMITTED transfers can be approved")
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_transfers SET status='APPROVED', approved_by=$1, approved_at=NOW() WHERE id=$2`, auth.UserID, id); err != nil {
				return err
			}
		case "REJECT":
			if strings.TrimSpace(reason) == "" {
				return domain.NewValidationError("rejection reason is required")
			}
			if status != "SUBMITTED" {
				return domain.NewConflictError(domain.CodeInvalidState, "only SUBMITTED transfers can be rejected")
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_transfers SET status='REJECTED', rejection_reason=$1 WHERE id=$2`, reason, id); err != nil {
				return err
			}
		case "CANCEL":
			if strings.TrimSpace(reason) == "" {
				return domain.NewValidationError("cancellation reason is required")
			}
			if status != "DRAFT" && status != "SUBMITTED" && status != "APPROVED" {
				return domain.NewConflictError(domain.CodeInvalidState, "cannot cancel transfer after dispatch")
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_transfers SET status='CANCELLED', cancellation_reason=$1 WHERE id=$2`, reason, id); err != nil {
				return err
			}
		default:
			return domain.NewValidationError("unknown transfer transition: " + action)
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &sBr, action, "STOCK_TRANSFER", &id, trNo, map[string]string{"status": status}, map[string]string{"action": action, "reason": reason})
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, auth, id)
}

// DispatchTransfer atomically removes stock from source warehouse ON_HAND and places it into destination warehouse IN_TRANSIT.
func (s *TransferService) DispatchTransfer(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, req DispatchTransferRequest, idempotencyKey string) (*domain.StockTransfer, error) {
	reqHash := repository.HashPayload(map[string]any{"id": id.String(), "req": req})
	err := db.WithTxRetry(ctx, s.pool, 3, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "TRANSFER_DISPATCH", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			return nil
		}

		var t domain.StockTransfer
		if err := tx.QueryRow(ctx, `
			SELECT id, organization_id, transfer_number, source_branch_id, source_warehouse_id,
				destination_branch_id, destination_warehouse_id, status
			FROM stock_transfers WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, id, auth.OrganizationID).Scan(&t.ID, &t.OrganizationID, &t.TransferNumber, &t.SourceBranchID, &t.SourceWarehouseID, &t.DestinationBranchID, &t.DestinationWarehouseID, &t.Status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock transfer")
			}
			return err
		}
		if !auth.CanAccessBranch(t.SourceBranchID) {
			return domain.NewForbiddenError("only an authorized user at the source branch can dispatch this transfer")
		}
		if t.Status != "APPROVED" {
			return domain.NewConflictError(domain.CodeInvalidState, fmt.Sprintf("transfer %s cannot be dispatched in status %s", t.TransferNumber, t.Status))
		}

		rows, err := tx.Query(ctx, `
			SELECT ti.id, ti.product_id, p.sku, ti.source_batch_id, ti.source_storage_location_id, ti.dest_storage_location_id,
				ti.requested_qty, ti.unit_cost
			FROM stock_transfer_items ti
			JOIN products p ON p.id = ti.product_id
			WHERE ti.transfer_id = $1
			ORDER BY ti.product_id ASC, ti.source_batch_id ASC NULLS FIRST, ti.id ASC
			FOR UPDATE OF ti
		`, t.ID)
		if err != nil {
			return err
		}
		type itemWork struct {
			id       uuid.UUID
			prodID   uuid.UUID
			sku      string
			batchID  *uuid.UUID
			srcLocID *uuid.UUID
			dstLocID *uuid.UUID
			qty      decimal.Decimal
			unitCost decimal.Decimal
		}
		var items []itemWork
		for rows.Next() {
			var w itemWork
			if err := rows.Scan(&w.id, &w.prodID, &w.sku, &w.batchID, &w.srcLocID, &w.dstLocID, &w.qty, &w.unitCost); err != nil {
				rows.Close()
				return err
			}
			items = append(items, w)
		}
		rows.Close()

		// Deterministic ordering
		sort.Slice(items, func(i, j int) bool {
			if items[i].prodID != items[j].prodID {
				return items[i].prodID.String() < items[j].prodID.String()
			}
			return uuidPtrStr(items[i].batchID) < uuidPtrStr(items[j].batchID)
		})

		for _, w := range items {
			srcKey := BalanceKey{
				OrganizationID:    t.OrganizationID,
				BranchID:          t.SourceBranchID,
				WarehouseID:       t.SourceWarehouseID,
				StorageLocationID: w.srcLocID,
				ProductID:         w.prodID,
				BatchID:           w.batchID,
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:             srcKey,
				SKU:             w.sku,
				TransactionType: "TRANSFER_OUT",
				BalanceBucket:   "ON_HAND",
				Delta:           w.qty.Neg(),
				UnitCost:        w.unitCost,
				ReferenceType:   "TRANSFER",
				ReferenceID:     &t.ID,
				ReferenceNumber: t.TransferNumber,
				Reason:          "Transfer dispatched to destination warehouse",
				IdempotencyKey:  idempotencyKey,
				CreatedBy:       auth.UserID,
			}); err != nil {
				return err
			}

			// Destination in-transit balance tracks incoming stock (batch_id kept nil or tracked on transfer item until destination batch created on receipt)
			dstKey := BalanceKey{
				OrganizationID:    t.OrganizationID,
				BranchID:          t.DestinationBranchID,
				WarehouseID:       t.DestinationWarehouseID,
				StorageLocationID: w.dstLocID,
				ProductID:         w.prodID,
			}
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:             dstKey,
				SKU:             w.sku,
				TransactionType: "IN_TRANSIT_IN",
				BalanceBucket:   "IN_TRANSIT",
				Delta:           w.qty,
				UnitCost:        w.unitCost,
				ReferenceType:   "TRANSFER",
				ReferenceID:     &t.ID,
				ReferenceNumber: t.TransferNumber,
				Reason:          "In-transit stock from transfer " + t.TransferNumber,
				IdempotencyKey:  idempotencyKey,
				CreatedBy:       auth.UserID,
			}); err != nil {
				return err
			}

			if _, err := tx.Exec(ctx, `UPDATE stock_transfer_items SET dispatched_qty = $1 WHERE id = $2`, w.qty, w.id); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE stock_transfers
			SET status = 'DISPATCHED', dispatch_reference = $1, dispatched_by = $2, dispatched_at = NOW()
			WHERE id = $3
		`, req.DispatchReference, auth.UserID, t.ID); err != nil {
			return err
		}

		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &t.SourceBranchID, "DISPATCH", "STOCK_TRANSFER", &t.ID, t.TransferNumber, map[string]string{"status": "APPROVED"}, map[string]any{"status": "DISPATCHED", "dispatch_reference": req.DispatchReference}); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "TRANSFER_DISPATCH", idempotencyKey, reqHash, 200, map[string]any{"transfer_id": t.ID, "status": "DISPATCHED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, auth, id)
}

// ReceiveTransfer receives full or partial in-transit stock into the destination warehouse, preserving batch identity and handling damaged/shortage quantities.
func (s *TransferService) ReceiveTransfer(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, req ReceiveTransferRequest, idempotencyKey string) (*domain.StockTransfer, error) {
	reqHash := repository.HashPayload(map[string]any{"id": id.String(), "req": req})
	err := db.WithTxRetry(ctx, s.pool, 3, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "TRANSFER_RECEIVE", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			return nil
		}

		var t domain.StockTransfer
		if err := tx.QueryRow(ctx, `
			SELECT id, organization_id, transfer_number, source_branch_id, source_warehouse_id,
				destination_branch_id, destination_warehouse_id, status
			FROM stock_transfers WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, id, auth.OrganizationID).Scan(&t.ID, &t.OrganizationID, &t.TransferNumber, &t.SourceBranchID, &t.SourceWarehouseID, &t.DestinationBranchID, &t.DestinationWarehouseID, &t.Status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock transfer")
			}
			return err
		}
		if !auth.CanAccessBranch(t.DestinationBranchID) {
			return domain.NewForbiddenError("only an authorized user at the destination branch can receive this transfer")
		}
		if t.Status != "DISPATCHED" && t.Status != "PARTIALLY_RECEIVED" {
			return domain.NewConflictError(domain.CodeInvalidState, fmt.Sprintf("transfer %s cannot be received in status %s", t.TransferNumber, t.Status))
		}

		// Lock all transfer items
		itemRows, err := tx.Query(ctx, `
			SELECT ti.id, ti.product_id, p.sku, ti.source_batch_id, ti.dest_storage_location_id,
				ti.dispatched_qty, ti.received_qty, ti.damaged_qty, ti.shortage_qty, ti.unit_cost
			FROM stock_transfer_items ti
			JOIN products p ON p.id = ti.product_id
			WHERE ti.transfer_id = $1
			ORDER BY ti.id ASC
			FOR UPDATE OF ti
		`, t.ID)
		if err != nil {
			return err
		}
		type trItemState struct {
			id         uuid.UUID
			prodID     uuid.UUID
			sku        string
			srcBatchID *uuid.UUID
			dstLocID   *uuid.UUID
			dispatched decimal.Decimal
			received   decimal.Decimal
			damaged    decimal.Decimal
			shortage   decimal.Decimal
			unitCost   decimal.Decimal
		}
		stateMap := make(map[uuid.UUID]*trItemState)
		for itemRows.Next() {
			var st trItemState
			if err := itemRows.Scan(&st.id, &st.prodID, &st.sku, &st.srcBatchID, &st.dstLocID, &st.dispatched, &st.received, &st.damaged, &st.shortage, &st.unitCost); err != nil {
				itemRows.Close()
				return err
			}
			stateMap[st.id] = &st
		}
		itemRows.Close()

		// Sort inputs deterministically
		sortedInputs := append([]ReceiveTransferItemInput(nil), req.Items...)
		sort.Slice(sortedInputs, func(i, j int) bool {
			return sortedInputs[i].TransferItemID.String() < sortedInputs[j].TransferItemID.String()
		})

		for _, in := range sortedInputs {
			st, ok := stateMap[in.TransferItemID]
			if !ok {
				return domain.NewValidationError("transfer item does not belong to this transfer")
			}
			if in.AcceptedQty.IsNegative() || in.DamagedQty.IsNegative() || in.ShortageQty.IsNegative() {
				return domain.NewValidationError("accepted, damaged, and shortage quantities cannot be negative")
			}
			totalAccounted := in.AcceptedQty.Add(in.DamagedQty).Add(in.ShortageQty)
			if totalAccounted.LessThanOrEqual(decimal.Zero) {
				return domain.NewValidationError("each receipt line must specify positive accepted, damaged, or shortage quantity")
			}
			remaining := st.dispatched.Sub(st.received).Sub(st.damaged).Sub(st.shortage)
			if totalAccounted.GreaterThan(remaining) {
				return domain.NewConflictError(domain.CodeConflict, fmt.Sprintf("SKU %s: receipt total (%s) exceeds remaining in-transit quantity (%s)", st.sku, totalAccounted.StringFixed(4), remaining.StringFixed(4)))
			}

			// 1. Reduce IN_TRANSIT at destination
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key: BalanceKey{
					OrganizationID:    t.OrganizationID,
					BranchID:          t.DestinationBranchID,
					WarehouseID:       t.DestinationWarehouseID,
					StorageLocationID: st.dstLocID,
					ProductID:         st.prodID,
				},
				SKU:             st.sku,
				TransactionType: "IN_TRANSIT_OUT",
				BalanceBucket:   "IN_TRANSIT",
				Delta:           totalAccounted.Neg(),
				UnitCost:        st.unitCost,
				ReferenceType:   "TRANSFER",
				ReferenceID:     &t.ID,
				ReferenceNumber: t.TransferNumber,
				Reason:          "In-transit cleared on transfer receipt",
				IdempotencyKey:  idempotencyKey,
				CreatedBy:       auth.UserID,
			}); err != nil {
				return err
			}

			// 2. Increase destination ON_HAND preserving source batch identity
			if in.AcceptedQty.IsPositive() {
				var destBatchID *uuid.UUID
				if st.srcBatchID != nil {
					bid, err := s.cloneOrUpdateDestBatchTx(ctx, tx, t, *st.srcBatchID, st.prodID, in.AcceptedQty, st.unitCost)
					if err != nil {
						return err
					}
					destBatchID = &bid
				}

				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID:    t.OrganizationID,
						BranchID:          t.DestinationBranchID,
						WarehouseID:       t.DestinationWarehouseID,
						StorageLocationID: st.dstLocID,
						ProductID:         st.prodID,
						BatchID:           destBatchID,
					},
					SKU:             st.sku,
					TransactionType: "TRANSFER_IN",
					BalanceBucket:   "ON_HAND",
					Delta:           in.AcceptedQty,
					UnitCost:        st.unitCost,
					ReferenceType:   "TRANSFER",
					ReferenceID:     &t.ID,
					ReferenceNumber: t.TransferNumber,
					Reason:          "Transfer received into destination warehouse",
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
			}

			// 3. Record damaged + shortage discrepancies in DAMAGED bucket for full stock conservation
			discrepancy := in.DamagedQty.Add(in.ShortageQty)
			if discrepancy.IsPositive() {
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID:    t.OrganizationID,
						BranchID:          t.DestinationBranchID,
						WarehouseID:       t.DestinationWarehouseID,
						StorageLocationID: st.dstLocID,
						ProductID:         st.prodID,
					},
					SKU:             st.sku,
					TransactionType: "DAMAGE_RECORD",
					BalanceBucket:   "DAMAGED",
					Delta:           discrepancy,
					UnitCost:        st.unitCost,
					ReferenceType:   "TRANSFER",
					ReferenceID:     &t.ID,
					ReferenceNumber: t.TransferNumber,
					Reason:          fmt.Sprintf("Transfer receipt discrepancy (damaged=%s, shortage=%s): %s", in.DamagedQty.StringFixed(2), in.ShortageQty.StringFixed(2), in.Notes),
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
			}

			st.received = st.received.Add(in.AcceptedQty)
			st.damaged = st.damaged.Add(in.DamagedQty)
			st.shortage = st.shortage.Add(in.ShortageQty)
			if _, err := tx.Exec(ctx, `
				UPDATE stock_transfer_items SET received_qty=$1, damaged_qty=$2, shortage_qty=$3 WHERE id=$4
			`, st.received, st.damaged, st.shortage, st.id); err != nil {
				return err
			}
		}

		allDone := true
		for _, st := range stateMap {
			rem := st.dispatched.Sub(st.received).Sub(st.damaged).Sub(st.shortage)
			if rem.IsPositive() {
				allDone = false
				break
			}
		}
		newStatus := "PARTIALLY_RECEIVED"
		if allDone {
			newStatus = "RECEIVED"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE stock_transfers
			SET status = $1, discrepancy_notes = COALESCE(NULLIF($2, ''), discrepancy_notes), received_by = $3, received_at = NOW()
			WHERE id = $4
		`, newStatus, req.DiscrepancyNotes, auth.UserID, t.ID); err != nil {
			return err
		}

		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &t.DestinationBranchID, "RECEIVE", "STOCK_TRANSFER", &t.ID, t.TransferNumber, map[string]string{"status": t.Status}, map[string]string{"status": newStatus}); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "TRANSFER_RECEIVE", idempotencyKey, reqHash, 200, map[string]any{"transfer_id": t.ID, "status": newStatus})
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, auth, id)
}

func (s *TransferService) CloseTransfer(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, notes string) (*domain.StockTransfer, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var t domain.StockTransfer
		if err := tx.QueryRow(ctx, `
			SELECT id, organization_id, transfer_number, source_branch_id, destination_branch_id, destination_warehouse_id, status
			FROM stock_transfers WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, id, auth.OrganizationID).Scan(&t.ID, &t.OrganizationID, &t.TransferNumber, &t.SourceBranchID, &t.DestinationBranchID, &t.DestinationWarehouseID, &t.Status); err != nil {
			return domain.NewNotFoundError("stock transfer")
		}
		if !auth.CanAccessBranch(t.DestinationBranchID) && !auth.CanAccessBranch(t.SourceBranchID) {
			return domain.NewForbiddenError("you do not have access to this transfer")
		}
		if t.Status != "RECEIVED" && t.Status != "PARTIALLY_RECEIVED" {
			return domain.NewConflictError(domain.CodeInvalidState, "only RECEIVED or PARTIALLY_RECEIVED transfers can be closed")
		}

		// If partially received, resolve remaining in-transit as shortage so no phantom in-transit stays stranded
		if t.Status == "PARTIALLY_RECEIVED" {
			rows, err := tx.Query(ctx, `
				SELECT ti.id, ti.product_id, p.sku, ti.dest_storage_location_id,
					(ti.dispatched_qty - ti.received_qty - ti.damaged_qty - ti.shortage_qty) AS rem, ti.unit_cost
				FROM stock_transfer_items ti
				JOIN products p ON p.id = ti.product_id
				WHERE ti.transfer_id = $1 AND (ti.dispatched_qty - ti.received_qty - ti.damaged_qty - ti.shortage_qty) > 0
				ORDER BY ti.id ASC
				FOR UPDATE OF ti
			`, t.ID)
			if err != nil {
				return err
			}
			type remWork struct {
				id       uuid.UUID
				prodID   uuid.UUID
				sku      string
				dstLocID *uuid.UUID
				rem      decimal.Decimal
				unitCost decimal.Decimal
			}
			var rems []remWork
			for rows.Next() {
				var r remWork
				if err := rows.Scan(&r.id, &r.prodID, &r.sku, &r.dstLocID, &r.rem, &r.unitCost); err != nil {
					rows.Close()
					return err
				}
				rems = append(rems, r)
			}
			rows.Close()

			for _, r := range rems {
				key := BalanceKey{
					OrganizationID:    t.OrganizationID,
					BranchID:          t.DestinationBranchID,
					WarehouseID:       t.DestinationWarehouseID,
					StorageLocationID: r.dstLocID,
					ProductID:         r.prodID,
				}
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key:             key,
					SKU:             r.sku,
					TransactionType: "IN_TRANSIT_OUT",
					BalanceBucket:   "IN_TRANSIT",
					Delta:           r.rem.Neg(),
					UnitCost:        r.unitCost,
					ReferenceType:   "TRANSFER",
					ReferenceID:     &t.ID,
					ReferenceNumber: t.TransferNumber,
					Reason:          "Transfer closed with unresolved shortage: " + notes,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key:             key,
					SKU:             r.sku,
					TransactionType: "DAMAGE_RECORD",
					BalanceBucket:   "DAMAGED",
					Delta:           r.rem,
					UnitCost:        r.unitCost,
					ReferenceType:   "TRANSFER",
					ReferenceID:     &t.ID,
					ReferenceNumber: t.TransferNumber,
					Reason:          "Transfer shortage recorded at close: " + notes,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE stock_transfer_items SET shortage_qty = shortage_qty + $1 WHERE id = $2`, r.rem, r.id); err != nil {
					return err
				}
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE stock_transfers SET status='CLOSED', discrepancy_notes=COALESCE(NULLIF($1,''), discrepancy_notes), closed_by=$2, closed_at=NOW() WHERE id=$3
		`, notes, auth.UserID, t.ID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &t.DestinationBranchID, "CLOSE", "STOCK_TRANSFER", &t.ID, t.TransferNumber, map[string]string{"status": t.Status}, map[string]string{"status": "CLOSED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, auth, id)
}

func (s *TransferService) cloneOrUpdateDestBatchTx(ctx context.Context, tx pgx.Tx, t domain.StockTransfer, srcBatchID, prodID uuid.UUID, qty, unitCost decimal.Decimal) (uuid.UUID, error) {
	var batchNo string
	var mfgDate, expDate *string
	var supID *uuid.UUID
	var grnID *uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT batch_number, manufacturing_date::text, expiry_date::text, supplier_id, grn_id
		FROM inventory_batches WHERE id = $1
	`, srcBatchID).Scan(&batchNo, &mfgDate, &expDate, &supID, &grnID); err != nil {
		return uuid.Nil, err
	}

	var destBatchID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM inventory_batches
		WHERE organization_id=$1 AND branch_id=$2 AND warehouse_id=$3 AND product_id=$4 AND batch_number=$5
		FOR UPDATE
	`, t.OrganizationID, t.DestinationBranchID, t.DestinationWarehouseID, prodID, batchNo).Scan(&destBatchID)
	if err == nil {
		_, err = tx.Exec(ctx, `
			UPDATE inventory_batches
			SET initial_qty = initial_qty + $1,
				status = CASE WHEN status = 'DEPLETED' THEN 'ACTIVE' ELSE status END
			WHERE id = $2
		`, qty, destBatchID)
		return destBatchID, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO inventory_batches (
			organization_id, branch_id, warehouse_id, product_id, supplier_id, grn_id, source_batch_id,
			batch_number, manufacturing_date, expiry_date, initial_qty, unit_cost, status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'ACTIVE')
		RETURNING id
	`, t.OrganizationID, t.DestinationBranchID, t.DestinationWarehouseID, prodID, supID, grnID, srcBatchID,
		batchNo, mfgDate, expDate, qty, unitCost).Scan(&destBatchID)
	return destBatchID, err
}
