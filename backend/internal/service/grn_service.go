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

type GRNService struct {
	pool   *pgxpool.Pool
	engine *InventoryEngine
}

func NewGRNService(pool *pgxpool.Pool, engine *InventoryEngine) *GRNService {
	return &GRNService{pool: pool, engine: engine}
}

type GRNItemInput struct {
	POItemID          uuid.UUID       `json:"po_item_id" validate:"required"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	BatchNumber       string          `json:"batch_number"`
	ManufacturingDate *string         `json:"manufacturing_date"`
	ExpiryDate        *string         `json:"expiry_date"`
	AcceptedQty       decimal.Decimal `json:"accepted_qty"`
	RejectedQty       decimal.Decimal `json:"rejected_qty"`
	UnitCost          decimal.Decimal `json:"unit_cost"`
	InspectionNotes   string          `json:"inspection_notes"`
	RejectionReason   string          `json:"rejection_reason"`
}

type CreateGRNRequest struct {
	PurchaseOrderID     uuid.UUID      `json:"purchase_order_id" validate:"required"`
	ReceivedDate        string         `json:"received_date"`
	SupplierDeliveryRef string         `json:"supplier_delivery_ref"`
	InspectionNotes     string         `json:"inspection_notes"`
	Items               []GRNItemInput `json:"items" validate:"required,min=1,dive"`
}

func (s *GRNService) ListGRNs(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, poID *uuid.UUID, status string, p domain.PaginationParams) (domain.PageResult[domain.GoodsReceivedNote], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.GoodsReceivedNote]{}, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"g.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("g.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("g.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	if poID != nil {
		where = append(where, fmt.Sprintf("g.purchase_order_id = $%d", idx))
		args = append(args, *poID)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("g.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	if p.Search != "" {
		where = append(where, fmt.Sprintf("(g.grn_number ILIKE $%d OR po.po_number ILIKE $%d OR sup.business_name ILIKE $%d OR g.supplier_delivery_ref ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+p.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM goods_received_notes g
		JOIN purchase_orders po ON po.id = g.purchase_order_id
		JOIN suppliers sup ON sup.id = g.supplier_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.GoodsReceivedNote]{}, err
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT g.id, g.organization_id, g.grn_number, g.purchase_order_id, po.po_number,
			g.supplier_id, sup.business_name, g.branch_id, br.name, g.warehouse_id, w.name,
			g.received_date::text, g.supplier_delivery_ref, g.inspection_notes, g.status,
			g.created_by, COALESCE(cu.full_name,''), g.posted_by, COALESCE(pu.full_name,''), g.posted_at,
			g.created_at, g.updated_at
		FROM goods_received_notes g
		JOIN purchase_orders po ON po.id = g.purchase_order_id
		JOIN suppliers sup ON sup.id = g.supplier_id
		JOIN branches br ON br.id = g.branch_id
		JOIN warehouses w ON w.id = g.warehouse_id
		LEFT JOIN users cu ON cu.id = g.created_by
		LEFT JOIN users pu ON pu.id = g.posted_by
		WHERE %s
		ORDER BY g.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.GoodsReceivedNote]{}, err
	}
	defer rows.Close()

	var list []domain.GoodsReceivedNote
	for rows.Next() {
		var g domain.GoodsReceivedNote
		if err := rows.Scan(
			&g.ID, &g.OrganizationID, &g.GRNNumber, &g.PurchaseOrderID, &g.PONumber,
			&g.SupplierID, &g.SupplierName, &g.BranchID, &g.BranchName, &g.WarehouseID, &g.WarehouseName,
			&g.ReceivedDate, &g.SupplierDeliveryRef, &g.InspectionNotes, &g.Status,
			&g.CreatedBy, &g.CreatedByName, &g.PostedBy, &g.PostedByName, &g.PostedAt,
			&g.CreatedAt, &g.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.GoodsReceivedNote]{}, err
		}
		list = append(list, g)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (s *GRNService) GetGRN(ctx context.Context, auth *domain.AuthContext, grnID uuid.UUID) (*domain.GoodsReceivedNote, error) {
	var g domain.GoodsReceivedNote
	err := s.pool.QueryRow(ctx, `
		SELECT g.id, g.organization_id, g.grn_number, g.purchase_order_id, po.po_number,
			g.supplier_id, sup.business_name, g.branch_id, br.name, g.warehouse_id, w.name,
			g.received_date::text, g.supplier_delivery_ref, g.inspection_notes, g.status,
			g.created_by, COALESCE(cu.full_name,''), g.posted_by, COALESCE(pu.full_name,''), g.posted_at,
			g.created_at, g.updated_at
		FROM goods_received_notes g
		JOIN purchase_orders po ON po.id = g.purchase_order_id
		JOIN suppliers sup ON sup.id = g.supplier_id
		JOIN branches br ON br.id = g.branch_id
		JOIN warehouses w ON w.id = g.warehouse_id
		LEFT JOIN users cu ON cu.id = g.created_by
		LEFT JOIN users pu ON pu.id = g.posted_by
		WHERE g.id = $1 AND g.organization_id = $2
	`, grnID, auth.OrganizationID).Scan(
		&g.ID, &g.OrganizationID, &g.GRNNumber, &g.PurchaseOrderID, &g.PONumber,
		&g.SupplierID, &g.SupplierName, &g.BranchID, &g.BranchName, &g.WarehouseID, &g.WarehouseName,
		&g.ReceivedDate, &g.SupplierDeliveryRef, &g.InspectionNotes, &g.Status,
		&g.CreatedBy, &g.CreatedByName, &g.PostedBy, &g.PostedByName, &g.PostedAt,
		&g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("goods received note")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(g.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	rows, err := s.pool.Query(ctx, `
		SELECT gi.id, gi.grn_id, gi.po_item_id, gi.product_id, p.sku, p.name,
			gi.storage_location_id, gi.batch_id, gi.batch_number,
			gi.manufacturing_date::text, gi.expiry_date::text,
			gi.received_qty, gi.accepted_qty, gi.rejected_qty, gi.unit_cost,
			gi.inspection_notes, gi.rejection_reason
		FROM grn_items gi
		JOIN products p ON p.id = gi.product_id
		WHERE gi.grn_id = $1
		ORDER BY gi.id ASC
	`, g.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	g.Items = []domain.GRNItem{}
	for rows.Next() {
		var it domain.GRNItem
		if err := rows.Scan(
			&it.ID, &it.GRNID, &it.POItemID, &it.ProductID, &it.ProductSKU, &it.ProductName,
			&it.StorageLocationID, &it.BatchID, &it.BatchNumber,
			&it.ManufacturingDate, &it.ExpiryDate,
			&it.ReceivedQty, &it.AcceptedQty, &it.RejectedQty, &it.UnitCost,
			&it.InspectionNotes, &it.RejectionReason,
		); err != nil {
			return nil, err
		}
		g.Items = append(g.Items, it)
	}
	return &g, rows.Err()
}

func (s *GRNService) CreateGRN(ctx context.Context, auth *domain.AuthContext, req CreateGRNRequest) (*domain.GoodsReceivedNote, error) {
	var grnID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var supID, brID, whID uuid.UUID
		var poStatus string
		if err := tx.QueryRow(ctx, `
			SELECT supplier_id, branch_id, warehouse_id, status
			FROM purchase_orders WHERE id = $1 AND organization_id = $2 FOR UPDATE
		`, req.PurchaseOrderID, auth.OrganizationID).Scan(&supID, &brID, &whID, &poStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("purchase order")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if poStatus != "APPROVED" && poStatus != "PARTIALLY_RECEIVED" {
			return domain.NewConflictError(domain.CodeInvalidState, "GRNs can only be created from APPROVED or PARTIALLY_RECEIVED purchase orders")
		}

		grnNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "GRN", 4)
		if err != nil {
			return err
		}
		recDate := time.Now().UTC().Format("2006-01-02")
		if strings.TrimSpace(req.ReceivedDate) != "" {
			recDate = req.ReceivedDate
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO goods_received_notes (
				organization_id, grn_number, purchase_order_id, supplier_id, branch_id, warehouse_id,
				received_date, supplier_delivery_ref, inspection_notes, status, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'DRAFT',$10)
			RETURNING id
		`, auth.OrganizationID, grnNo, req.PurchaseOrderID, supID, brID, whID,
			recDate, req.SupplierDeliveryRef, req.InspectionNotes, auth.UserID).Scan(&grnID); err != nil {
			return err
		}

		for _, item := range req.Items {
			var prodID uuid.UUID
			var baseOrdered, recBase, convFactor, poUnitCost decimal.Decimal
			var trackBatch, trackExpiry bool
			var sku string
			err := tx.QueryRow(ctx, `
				SELECT poi.product_id, poi.base_ordered_qty, poi.received_base_qty, poi.conversion_factor, poi.unit_cost,
					p.track_batch, p.track_expiry, p.sku
				FROM purchase_order_items poi
				JOIN products p ON p.id = poi.product_id
				WHERE poi.id = $1 AND poi.purchase_order_id = $2
			`, item.POItemID, req.PurchaseOrderID).Scan(&prodID, &baseOrdered, &recBase, &convFactor, &poUnitCost, &trackBatch, &trackExpiry, &sku)
			if err != nil {
				return domain.NewNotFoundError("purchase order line item")
			}

			if item.AcceptedQty.IsNegative() || item.RejectedQty.IsNegative() {
				return domain.NewValidationError("accepted and rejected quantities cannot be negative")
			}
			totalRec := item.AcceptedQty.Add(item.RejectedQty)
			if totalRec.LessThanOrEqual(decimal.Zero) {
				return domain.NewValidationError("each GRN line must have accepted_qty + rejected_qty > 0")
			}
			remaining := baseOrdered.Sub(recBase)
			if totalRec.GreaterThan(remaining) {
				return domain.NewValidationError(fmt.Sprintf("SKU %s: received quantity (%s) exceeds remaining PO quantity (%s)", sku, totalRec.StringFixed(2), remaining.StringFixed(2)))
			}
			if err := validateBatchExpiryDates(sku, trackBatch, trackExpiry, item.BatchNumber, item.ManufacturingDate, item.ExpiryDate, item.AcceptedQty.IsPositive()); err != nil {
				return err
			}

			unitCost := item.UnitCost
			if unitCost.IsZero() && poUnitCost.IsPositive() && convFactor.IsPositive() {
				unitCost = poUnitCost.Div(convFactor).Round(4)
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO grn_items (
					grn_id, po_item_id, product_id, storage_location_id, batch_number, manufacturing_date, expiry_date,
					received_qty, accepted_qty, rejected_qty, unit_cost, inspection_notes, rejection_reason
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			`, grnID, item.POItemID, prodID, item.StorageLocationID, strings.TrimSpace(item.BatchNumber),
				item.ManufacturingDate, item.ExpiryDate, totalRec, item.AcceptedQty, item.RejectedQty, unitCost,
				item.InspectionNotes, item.RejectionReason); err != nil {
				return err
			}
		}

		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "CREATE", "GRN", &grnID, grnNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetGRN(ctx, auth, grnID)
}

// PostGRN atomically posts a draft GRN: validates PO state & remaining quantities, creates/updates batches,
// updates inventory_balances, appends immutable stock_ledger rows, updates PO received quantities & status,
// and enforces idempotency — all inside a single PostgreSQL transaction.
func (s *GRNService) PostGRN(ctx context.Context, auth *domain.AuthContext, grnID uuid.UUID, idempotencyKey string) (*domain.GoodsReceivedNote, error) {
	reqHash := repository.HashPayload(map[string]string{"grn_id": grnID.String()})
	var alreadyReplayed bool

	err := db.WithTxRetry(ctx, s.pool, 3, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "GRN_POST", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			alreadyReplayed = true
			return nil
		}

		var g domain.GoodsReceivedNote
		err = tx.QueryRow(ctx, `
			SELECT id, organization_id, grn_number, purchase_order_id, supplier_id, branch_id, warehouse_id, status
			FROM goods_received_notes
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, grnID, auth.OrganizationID).Scan(&g.ID, &g.OrganizationID, &g.GRNNumber, &g.PurchaseOrderID, &g.SupplierID, &g.BranchID, &g.WarehouseID, &g.Status)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("goods received note")
			}
			return err
		}
		if !auth.CanAccessBranch(g.BranchID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if g.Status != "DRAFT" {
			return domain.NewConflictError(domain.CodeInvalidState, fmt.Sprintf("GRN %s cannot be posted because its status is %s", g.GRNNumber, g.Status))
		}

		var poStatus, poNumber string
		if err := tx.QueryRow(ctx, `
			SELECT status, po_number FROM purchase_orders WHERE id = $1 FOR UPDATE
		`, g.PurchaseOrderID).Scan(&poStatus, &poNumber); err != nil {
			return err
		}
		if poStatus != "APPROVED" && poStatus != "PARTIALLY_RECEIVED" {
			return domain.NewConflictError(domain.CodeInvalidState, fmt.Sprintf("PO %s has status %s and cannot accept receipts", poNumber, poStatus))
		}

		// Lock PO items deterministically
		poItemRows, err := tx.Query(ctx, `
			SELECT id, product_id, base_ordered_qty, received_base_qty, rejected_base_qty
			FROM purchase_order_items
			WHERE purchase_order_id = $1
			ORDER BY id ASC
			FOR UPDATE
		`, g.PurchaseOrderID)
		if err != nil {
			return err
		}
		type poItemState struct {
			id        uuid.UUID
			productID uuid.UUID
			ordered   decimal.Decimal
			received  decimal.Decimal
			rejected  decimal.Decimal
		}
		poItemsMap := make(map[uuid.UUID]*poItemState)
		for poItemRows.Next() {
			var it poItemState
			if err := poItemRows.Scan(&it.id, &it.productID, &it.ordered, &it.received, &it.rejected); err != nil {
				poItemRows.Close()
				return err
			}
			poItemsMap[it.id] = &it
		}
		poItemRows.Close()

		// Lock GRN items
		grnRows, err := tx.Query(ctx, `
			SELECT gi.id, gi.po_item_id, gi.product_id, gi.storage_location_id, gi.batch_number,
				gi.manufacturing_date::text, gi.expiry_date::text,
				gi.received_qty, gi.accepted_qty, gi.rejected_qty, gi.unit_cost,
				p.sku, p.track_batch, p.track_expiry
			FROM grn_items gi
			JOIN products p ON p.id = gi.product_id
			WHERE gi.grn_id = $1
			ORDER BY gi.product_id ASC, gi.id ASC
			FOR UPDATE OF gi
		`, grnID)
		if err != nil {
			return err
		}
		type grnLineWork struct {
			item        domain.GRNItem
			sku         string
			trackBatch  bool
			trackExpiry bool
		}
		var lines []grnLineWork
		for grnRows.Next() {
			var w grnLineWork
			if err := grnRows.Scan(
				&w.item.ID, &w.item.POItemID, &w.item.ProductID, &w.item.StorageLocationID, &w.item.BatchNumber,
				&w.item.ManufacturingDate, &w.item.ExpiryDate,
				&w.item.ReceivedQty, &w.item.AcceptedQty, &w.item.RejectedQty, &w.item.UnitCost,
				&w.sku, &w.trackBatch, &w.trackExpiry,
			); err != nil {
				grnRows.Close()
				return err
			}
			lines = append(lines, w)
		}
		grnRows.Close()

		if len(lines) == 0 {
			return domain.NewValidationError("GRN has no line items")
		}

		// Sort lines deterministically by ProductID -> BatchNumber -> ID to preserve lock order
		sort.Slice(lines, func(i, j int) bool {
			if lines[i].item.ProductID != lines[j].item.ProductID {
				return lines[i].item.ProductID.String() < lines[j].item.ProductID.String()
			}
			if lines[i].item.BatchNumber != lines[j].item.BatchNumber {
				return lines[i].item.BatchNumber < lines[j].item.BatchNumber
			}
			return lines[i].item.ID.String() < lines[j].item.ID.String()
		})

		for _, w := range lines {
			poIt, ok := poItemsMap[w.item.POItemID]
			if !ok {
				return domain.NewValidationError("GRN line references an unknown PO item")
			}
			remaining := poIt.ordered.Sub(poIt.received)
			totalClaimed := w.item.AcceptedQty.Add(w.item.RejectedQty)
			if totalClaimed.GreaterThan(remaining) {
				return domain.NewConflictError(domain.CodeConflict, fmt.Sprintf("SKU %s: GRN quantity (%s) exceeds remaining PO quantity (%s) — concurrent receipt detected", w.sku, totalClaimed.StringFixed(4), remaining.StringFixed(4)))
			}
			if err := validateBatchExpiryDates(w.sku, w.trackBatch, w.trackExpiry, w.item.BatchNumber, w.item.ManufacturingDate, w.item.ExpiryDate, w.item.AcceptedQty.IsPositive()); err != nil {
				return err
			}

			var batchID *uuid.UUID
			if w.item.AcceptedQty.IsPositive() && (w.trackBatch || strings.TrimSpace(w.item.BatchNumber) != "") {
				bid, err := s.upsertBatchForGRNTx(ctx, tx, g, w.item)
				if err != nil {
					return err
				}
				batchID = &bid
				if _, err := tx.Exec(ctx, `UPDATE grn_items SET batch_id = $1 WHERE id = $2`, bid, w.item.ID); err != nil {
					return err
				}
			}

			if w.item.AcceptedQty.IsPositive() {
				// 1. Reduce PO incoming projection
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID: g.OrganizationID,
						BranchID:       g.BranchID,
						WarehouseID:    g.WarehouseID,
						ProductID:      w.item.ProductID,
					},
					SKU:             w.sku,
					TransactionType: "PO_INCOMING_RELEASE",
					BalanceBucket:   "INCOMING",
					Delta:           w.item.AcceptedQty.Neg(),
					UnitCost:        w.item.UnitCost,
					ReferenceType:   "GRN",
					ReferenceID:     &g.ID,
					ReferenceNumber: g.GRNNumber,
					Reason:          "PO incoming fulfilled via GRN " + g.GRNNumber,
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}

				// 2. Increase physical ON_HAND stock
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID:    g.OrganizationID,
						BranchID:          g.BranchID,
						WarehouseID:       g.WarehouseID,
						StorageLocationID: w.item.StorageLocationID,
						ProductID:         w.item.ProductID,
						BatchID:           batchID,
					},
					SKU:             w.sku,
					TransactionType: "PURCHASE_RECEIPT",
					BalanceBucket:   "ON_HAND",
					Delta:           w.item.AcceptedQty,
					UnitCost:        w.item.UnitCost,
					ReferenceType:   "GRN",
					ReferenceID:     &g.ID,
					ReferenceNumber: g.GRNNumber,
					Reason:          fmt.Sprintf("Goods received against %s", poNumber),
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
			}

			// 3. Record rejected/damaged goods in DAMAGED bucket (never into ON_HAND / available)
			if w.item.RejectedQty.IsPositive() {
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key: BalanceKey{
						OrganizationID:    g.OrganizationID,
						BranchID:          g.BranchID,
						WarehouseID:       g.WarehouseID,
						StorageLocationID: w.item.StorageLocationID,
						ProductID:         w.item.ProductID,
					},
					SKU:             w.sku,
					TransactionType: "DAMAGE_RECORD",
					BalanceBucket:   "DAMAGED",
					Delta:           w.item.RejectedQty,
					UnitCost:        w.item.UnitCost,
					ReferenceType:   "GRN",
					ReferenceID:     &g.ID,
					ReferenceNumber: g.GRNNumber,
					Reason:          "Rejected at GRN inspection: " + w.item.RejectionReason,
					IdempotencyKey:  idempotencyKey,
					CreatedBy:       auth.UserID,
				}); err != nil {
					return err
				}
			}

			poIt.received = poIt.received.Add(w.item.AcceptedQty)
			poIt.rejected = poIt.rejected.Add(w.item.RejectedQty)
			if _, err := tx.Exec(ctx, `
				UPDATE purchase_order_items SET received_base_qty = $1, rejected_base_qty = $2 WHERE id = $3
			`, poIt.received, poIt.rejected, poIt.id); err != nil {
				return err
			}
		}

		// Determine updated PO status
		allReceived := true
		for _, it := range poItemsMap {
			if it.received.LessThan(it.ordered) {
				allReceived = false
				break
			}
		}
		newPOStatus := "PARTIALLY_RECEIVED"
		if allReceived {
			newPOStatus = "FULLY_RECEIVED"
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status = $1 WHERE id = $2`, newPOStatus, g.PurchaseOrderID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE goods_received_notes
			SET status = 'POSTED', posted_by = $1, posted_at = NOW(), idempotency_key = $2
			WHERE id = $3
		`, auth.UserID, idempotencyKey, g.ID); err != nil {
			return err
		}

		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &g.BranchID, "POST", "GRN", &g.ID, g.GRNNumber, map[string]string{"status": "DRAFT"}, map[string]string{"status": "POSTED", "po_status": newPOStatus}); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "GRN_POST", idempotencyKey, reqHash, 200, map[string]any{"grn_id": g.ID, "status": "POSTED"})
	})
	if err != nil {
		return nil, err
	}
	_ = alreadyReplayed
	return s.GetGRN(ctx, auth, grnID)
}

func (s *GRNService) upsertBatchForGRNTx(ctx context.Context, tx pgx.Tx, g domain.GoodsReceivedNote, it domain.GRNItem) (uuid.UUID, error) {
	batchNo := strings.TrimSpace(it.BatchNumber)
	var batchID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM inventory_batches
		WHERE organization_id = $1 AND branch_id = $2 AND warehouse_id = $3 AND product_id = $4 AND batch_number = $5
		FOR UPDATE
	`, g.OrganizationID, g.BranchID, g.WarehouseID, it.ProductID, batchNo).Scan(&batchID)
	if err == nil {
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_batches
			SET initial_qty = initial_qty + $1,
				status = CASE WHEN status = 'DEPLETED' THEN 'ACTIVE' ELSE status END
			WHERE id = $2
		`, it.AcceptedQty, batchID); err != nil {
			return uuid.Nil, err
		}
		return batchID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO inventory_batches (
			organization_id, branch_id, warehouse_id, product_id, supplier_id, grn_id,
			batch_number, manufacturing_date, expiry_date, initial_qty, unit_cost, status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'ACTIVE')
		RETURNING id
	`, g.OrganizationID, g.BranchID, g.WarehouseID, it.ProductID, g.SupplierID, g.ID,
		batchNo, it.ManufacturingDate, it.ExpiryDate, it.AcceptedQty, it.UnitCost).Scan(&batchID)
	return batchID, err
}

func validateBatchExpiryDates(sku string, trackBatch, trackExpiry bool, batchNo string, mfgStr, expStr *string, acceptingStock bool) error {
	if (trackBatch || trackExpiry) && strings.TrimSpace(batchNo) == "" {
		return domain.NewValidationError(fmt.Sprintf("SKU %s requires a batch/lot number", sku))
	}
	if trackExpiry && (expStr == nil || strings.TrimSpace(*expStr) == "") {
		return domain.NewValidationError(fmt.Sprintf("SKU %s requires an expiry date", sku))
	}
	var mfg, exp time.Time
	var hasMfg, hasExp bool
	if mfgStr != nil && strings.TrimSpace(*mfgStr) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*mfgStr))
		if err != nil {
			return domain.NewValidationError(fmt.Sprintf("SKU %s: invalid manufacturing_date (expected YYYY-MM-DD)", sku))
		}
		mfg = t
		hasMfg = true
	}
	if expStr != nil && strings.TrimSpace(*expStr) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*expStr))
		if err != nil {
			return domain.NewValidationError(fmt.Sprintf("SKU %s: invalid expiry_date (expected YYYY-MM-DD)", sku))
		}
		exp = t
		hasExp = true
	}
	if hasMfg && hasExp && !exp.After(mfg) {
		return domain.NewValidationError(fmt.Sprintf("SKU %s: expiry_date must be after manufacturing_date", sku))
	}
	if hasExp && acceptingStock {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		if exp.Before(today) {
			return domain.NewValidationError(fmt.Sprintf("SKU %s: cannot accept already-expired batch (expiry %s)", sku, exp.Format("2006-01-02")))
		}
	}
	return nil
}
