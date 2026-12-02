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

type PurchaseOrderService struct {
	pool   *pgxpool.Pool
	engine *InventoryEngine
}

func NewPurchaseOrderService(pool *pgxpool.Pool, engine *InventoryEngine) *PurchaseOrderService {
	return &PurchaseOrderService{pool: pool, engine: engine}
}

type PurchaseOrderItemInput struct {
	ProductID   uuid.UUID       `json:"product_id" validate:"required"`
	UnitID      *uuid.UUID      `json:"unit_id"`
	OrderedQty  decimal.Decimal `json:"ordered_qty" validate:"required"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
	DiscountPct decimal.Decimal `json:"discount_pct"`
	TaxRate     decimal.Decimal `json:"tax_rate"`
	Notes       string          `json:"notes"`
}

type PurchaseOrderRequest struct {
	SupplierID           uuid.UUID                `json:"supplier_id" validate:"required"`
	BranchID             uuid.UUID                `json:"branch_id" validate:"required"`
	WarehouseID          uuid.UUID                `json:"warehouse_id" validate:"required"`
	OrderDate            string                   `json:"order_date"`
	ExpectedDeliveryDate *string                  `json:"expected_delivery_date"`
	Currency             string                   `json:"currency"`
	Notes                string                   `json:"notes"`
	Items                []PurchaseOrderItemInput `json:"items" validate:"required,min=1,dive"`
}

type POFilter struct {
	OrganizationID uuid.UUID
	BranchID       *uuid.UUID
	SupplierID     *uuid.UUID
	Status         string
	OverdueOnly    bool
	Pagination     domain.PaginationParams
}

func (s *PurchaseOrderService) ListPurchaseOrders(ctx context.Context, auth *domain.AuthContext, f POFilter) (domain.PageResult[domain.PurchaseOrder], error) {
	f.Pagination.Normalize()
	if f.BranchID != nil && !auth.CanAccessBranch(*f.BranchID) {
		return domain.PageResult[domain.PurchaseOrder]{}, domain.NewForbiddenError("you do not have access to this branch")
	}

	where := []string{"po.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("po.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if f.BranchID != nil {
		where = append(where, fmt.Sprintf("po.branch_id = $%d", idx))
		args = append(args, *f.BranchID)
		idx++
	}
	if f.SupplierID != nil {
		where = append(where, fmt.Sprintf("po.supplier_id = $%d", idx))
		args = append(args, *f.SupplierID)
		idx++
	}
	if f.Status != "" {
		where = append(where, fmt.Sprintf("po.status = $%d", idx))
		args = append(args, f.Status)
		idx++
	}
	if f.OverdueOnly {
		where = append(where, "po.expected_delivery_date IS NOT NULL AND po.expected_delivery_date < CURRENT_DATE AND po.status IN ('APPROVED','PARTIALLY_RECEIVED')")
	}
	if f.Pagination.Search != "" {
		where = append(where, fmt.Sprintf("(po.po_number ILIKE $%d OR sup.business_name ILIKE $%d OR br.name ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+f.Pagination.Search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM purchase_orders po
		JOIN suppliers sup ON sup.id = po.supplier_id
		JOIN branches br ON br.id = po.branch_id
		WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.PurchaseOrder]{}, err
	}

	q := fmt.Sprintf(`
		SELECT po.id, po.organization_id, po.po_number, po.supplier_id, sup.business_name,
			po.branch_id, br.name, po.warehouse_id, w.name, po.order_date::text, po.expected_delivery_date::text,
			(po.expected_delivery_date IS NOT NULL AND po.expected_delivery_date < CURRENT_DATE AND po.status IN ('APPROVED','PARTIALLY_RECEIVED')) AS is_overdue,
			po.currency, po.subtotal, po.discount_total, po.tax_total, po.grand_total, po.status, po.notes,
			po.rejection_reason, po.cancellation_reason, po.created_by, COALESCE(cu.full_name,''),
			po.submitted_by, po.submitted_at, po.approved_by, COALESCE(au.full_name,''), po.approved_at,
			po.closed_by, po.closed_at, po.created_at, po.updated_at
		FROM purchase_orders po
		JOIN suppliers sup ON sup.id = po.supplier_id
		JOIN branches br ON br.id = po.branch_id
		JOIN warehouses w ON w.id = po.warehouse_id
		LEFT JOIN users cu ON cu.id = po.created_by
		LEFT JOIN users au ON au.id = po.approved_by
		WHERE %s
		ORDER BY po.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.PurchaseOrder]{}, err
	}
	defer rows.Close()

	var items []domain.PurchaseOrder
	for rows.Next() {
		var po domain.PurchaseOrder
		if err := rows.Scan(
			&po.ID, &po.OrganizationID, &po.PONumber, &po.SupplierID, &po.SupplierName,
			&po.BranchID, &po.BranchName, &po.WarehouseID, &po.WarehouseName, &po.OrderDate, &po.ExpectedDeliveryDate,
			&po.IsOverdue, &po.Currency, &po.Subtotal, &po.DiscountTotal, &po.TaxTotal, &po.GrandTotal, &po.Status, &po.Notes,
			&po.RejectionReason, &po.CancellationReason, &po.CreatedBy, &po.CreatedByName,
			&po.SubmittedBy, &po.SubmittedAt, &po.ApprovedBy, &po.ApprovedByName, &po.ApprovedAt,
			&po.ClosedBy, &po.ClosedAt, &po.CreatedAt, &po.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.PurchaseOrder]{}, err
		}
		items = append(items, po)
	}
	return domain.NewPageResult(items, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}

func (s *PurchaseOrderService) GetPurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID) (*domain.PurchaseOrder, error) {
	var po domain.PurchaseOrder
	err := s.pool.QueryRow(ctx, `
		SELECT po.id, po.organization_id, po.po_number, po.supplier_id, sup.business_name,
			po.branch_id, br.name, po.warehouse_id, w.name, po.order_date::text, po.expected_delivery_date::text,
			(po.expected_delivery_date IS NOT NULL AND po.expected_delivery_date < CURRENT_DATE AND po.status IN ('APPROVED','PARTIALLY_RECEIVED')),
			po.currency, po.subtotal, po.discount_total, po.tax_total, po.grand_total, po.status, po.notes,
			po.rejection_reason, po.cancellation_reason, po.created_by, COALESCE(cu.full_name,''),
			po.submitted_by, po.submitted_at, po.approved_by, COALESCE(au.full_name,''), po.approved_at,
			po.closed_by, po.closed_at, po.created_at, po.updated_at
		FROM purchase_orders po
		JOIN suppliers sup ON sup.id = po.supplier_id
		JOIN branches br ON br.id = po.branch_id
		JOIN warehouses w ON w.id = po.warehouse_id
		LEFT JOIN users cu ON cu.id = po.created_by
		LEFT JOIN users au ON au.id = po.approved_by
		WHERE po.id = $1 AND po.organization_id = $2
	`, poID, auth.OrganizationID).Scan(
		&po.ID, &po.OrganizationID, &po.PONumber, &po.SupplierID, &po.SupplierName,
		&po.BranchID, &po.BranchName, &po.WarehouseID, &po.WarehouseName, &po.OrderDate, &po.ExpectedDeliveryDate,
		&po.IsOverdue, &po.Currency, &po.Subtotal, &po.DiscountTotal, &po.TaxTotal, &po.GrandTotal, &po.Status, &po.Notes,
		&po.RejectionReason, &po.CancellationReason, &po.CreatedBy, &po.CreatedByName,
		&po.SubmittedBy, &po.SubmittedAt, &po.ApprovedBy, &po.ApprovedByName, &po.ApprovedAt,
		&po.ClosedBy, &po.ClosedAt, &po.CreatedAt, &po.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("purchase order")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(po.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	iRows, err := s.pool.Query(ctx, `
		SELECT poi.id, poi.purchase_order_id, poi.product_id, p.sku, p.name, p.track_batch, p.track_expiry,
			poi.unit_id, u.code, poi.conversion_factor, poi.ordered_qty, poi.base_ordered_qty,
			poi.received_base_qty, poi.rejected_base_qty, (poi.base_ordered_qty - poi.received_base_qty),
			poi.unit_cost, poi.discount_pct, poi.tax_rate, poi.line_total, poi.notes
		FROM purchase_order_items poi
		JOIN products p ON p.id = poi.product_id
		JOIN product_units u ON u.id = poi.unit_id
		WHERE poi.purchase_order_id = $1
		ORDER BY poi.created_at ASC, poi.id ASC
	`, po.ID)
	if err != nil {
		return nil, err
	}
	defer iRows.Close()
	po.Items = []domain.PurchaseOrderItem{}
	for iRows.Next() {
		var it domain.PurchaseOrderItem
		if err := iRows.Scan(
			&it.ID, &it.PurchaseOrderID, &it.ProductID, &it.ProductSKU, &it.ProductName, &it.TrackBatch, &it.TrackExpiry,
			&it.UnitID, &it.UnitCode, &it.ConversionFactor, &it.OrderedQty, &it.BaseOrderedQty,
			&it.ReceivedBaseQty, &it.RejectedBaseQty, &it.RemainingBaseQty,
			&it.UnitCost, &it.DiscountPct, &it.TaxRate, &it.LineTotal, &it.Notes,
		); err != nil {
			return nil, err
		}
		po.Items = append(po.Items, it)
	}
	return &po, iRows.Err()
}

func (s *PurchaseOrderService) CreatePurchaseOrder(ctx context.Context, auth *domain.AuthContext, req PurchaseOrderRequest) (*domain.PurchaseOrder, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	var poID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.validatePORefsTx(ctx, tx, auth.OrganizationID, req); err != nil {
			return err
		}
		poNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "PO", 4)
		if err != nil {
			return err
		}
		orderDate := time.Now().UTC().Format("2006-01-02")
		if strings.TrimSpace(req.OrderDate) != "" {
			orderDate = req.OrderDate
		}
		currency := strings.ToUpper(strings.TrimSpace(req.Currency))
		if currency == "" {
			_ = tx.QueryRow(ctx, `SELECT base_currency FROM organizations WHERE id = $1`, auth.OrganizationID).Scan(&currency)
			if currency == "" {
				currency = "USD"
			}
		}

		lines, subtotal, discountTotal, taxTotal, grandTotal, err := s.computePOLinesTx(ctx, tx, auth.OrganizationID, req.Items)
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO purchase_orders (
				organization_id, po_number, supplier_id, branch_id, warehouse_id,
				order_date, expected_delivery_date, currency, subtotal, discount_total, tax_total, grand_total,
				status, notes, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'DRAFT',$13,$14)
			RETURNING id
		`, auth.OrganizationID, poNo, req.SupplierID, req.BranchID, req.WarehouseID,
			orderDate, req.ExpectedDeliveryDate, currency, subtotal, discountTotal, taxTotal, grandTotal,
			req.Notes, auth.UserID).Scan(&poID)
		if err != nil {
			return err
		}

		for _, ln := range lines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO purchase_order_items (
					purchase_order_id, product_id, unit_id, conversion_factor, ordered_qty, base_ordered_qty,
					unit_cost, discount_pct, tax_rate, line_total, notes
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			`, poID, ln.ProductID, ln.UnitID, ln.ConversionFactor, ln.OrderedQty, ln.BaseOrderedQty,
				ln.UnitCost, ln.DiscountPct, ln.TaxRate, ln.LineTotal, ln.Notes); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "CREATE", "PURCHASE_ORDER", &poID, poNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) UpdatePurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID, req PurchaseOrderRequest) (*domain.PurchaseOrder, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, poNo string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, po_number, branch_id FROM purchase_orders WHERE id=$1 AND organization_id=$2 FOR UPDATE`, poID, auth.OrganizationID).Scan(&status, &poNo, &brID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("purchase order")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "DRAFT" {
			return domain.NewConflictError(domain.CodeInvalidState, "only DRAFT purchase orders can be edited")
		}
		if err := s.validatePORefsTx(ctx, tx, auth.OrganizationID, req); err != nil {
			return err
		}
		lines, subtotal, discountTotal, taxTotal, grandTotal, err := s.computePOLinesTx(ctx, tx, auth.OrganizationID, req.Items)
		if err != nil {
			return err
		}
		orderDate := time.Now().UTC().Format("2006-01-02")
		if strings.TrimSpace(req.OrderDate) != "" {
			orderDate = req.OrderDate
		}
		currency := strings.ToUpper(strings.TrimSpace(req.Currency))
		if currency == "" {
			currency = "USD"
		}

		if _, err := tx.Exec(ctx, `
			UPDATE purchase_orders
			SET supplier_id=$1, branch_id=$2, warehouse_id=$3, order_date=$4, expected_delivery_date=$5,
				currency=$6, subtotal=$7, discount_total=$8, tax_total=$9, grand_total=$10, notes=$11
			WHERE id=$12
		`, req.SupplierID, req.BranchID, req.WarehouseID, orderDate, req.ExpectedDeliveryDate,
			currency, subtotal, discountTotal, taxTotal, grandTotal, req.Notes, poID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_items WHERE purchase_order_id = $1`, poID); err != nil {
			return err
		}
		for _, ln := range lines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO purchase_order_items (
					purchase_order_id, product_id, unit_id, conversion_factor, ordered_qty, base_ordered_qty,
					unit_cost, discount_pct, tax_rate, line_total, notes
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			`, poID, ln.ProductID, ln.UnitID, ln.ConversionFactor, ln.OrderedQty, ln.BaseOrderedQty,
				ln.UnitCost, ln.DiscountPct, ln.TaxRate, ln.LineTotal, ln.Notes); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "UPDATE", "PURCHASE_ORDER", &poID, poNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) SubmitPurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID) (*domain.PurchaseOrder, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, poNo string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, po_number, branch_id FROM purchase_orders WHERE id=$1 AND organization_id=$2 FOR UPDATE`, poID, auth.OrganizationID).Scan(&status, &poNo, &brID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("purchase order")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "DRAFT" {
			return domain.NewConflictError(domain.CodeInvalidState, "only DRAFT purchase orders can be submitted")
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='SUBMITTED', submitted_by=$1, submitted_at=NOW() WHERE id=$2`, auth.UserID, poID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "SUBMIT", "PURCHASE_ORDER", &poID, poNo, map[string]string{"status": status}, map[string]string{"status": "SUBMITTED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) ApprovePurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID) (*domain.PurchaseOrder, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, poNo string
		var brID, whID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, po_number, branch_id, warehouse_id FROM purchase_orders WHERE id=$1 AND organization_id=$2 FOR UPDATE`, poID, auth.OrganizationID).Scan(&status, &poNo, &brID, &whID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("purchase order")
			}
			return err
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "SUBMITTED" {
			return domain.NewConflictError(domain.CodeInvalidState, "only SUBMITTED purchase orders can be approved")
		}

		// Lock PO items in deterministic order and increment incoming_qty projection + ledger
		rows, err := tx.Query(ctx, `
			SELECT poi.product_id, p.sku, poi.base_ordered_qty, poi.unit_cost
			FROM purchase_order_items poi
			JOIN products p ON p.id = poi.product_id
			WHERE poi.purchase_order_id = $1
			ORDER BY poi.product_id ASC, poi.id ASC
			FOR UPDATE OF poi
		`, poID)
		if err != nil {
			return err
		}
		type incLine struct {
			prodID   uuid.UUID
			sku      string
			qty      decimal.Decimal
			unitCost decimal.Decimal
		}
		var lines []incLine
		for rows.Next() {
			var l incLine
			if err := rows.Scan(&l.prodID, &l.sku, &l.qty, &l.unitCost); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()

		for _, l := range lines {
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key: BalanceKey{
					OrganizationID: auth.OrganizationID,
					BranchID:       brID,
					WarehouseID:    whID,
					ProductID:      l.prodID,
				},
				SKU:             l.sku,
				TransactionType: "PO_INCOMING",
				BalanceBucket:   "INCOMING",
				Delta:           l.qty,
				UnitCost:        l.unitCost,
				ReferenceType:   "PURCHASE_ORDER",
				ReferenceID:     &poID,
				ReferenceNumber: poNo,
				Reason:          "Purchase order approved; stock expected incoming",
				CreatedBy:       auth.UserID,
			}); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='APPROVED', approved_by=$1, approved_at=NOW() WHERE id=$2`, auth.UserID, poID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "APPROVE", "PURCHASE_ORDER", &poID, poNo, map[string]string{"status": status}, map[string]string{"status": "APPROVED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) RejectPurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID, reason string) (*domain.PurchaseOrder, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, domain.NewValidationError("rejection reason is required")
	}
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, poNo string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, po_number, branch_id FROM purchase_orders WHERE id=$1 AND organization_id=$2 FOR UPDATE`, poID, auth.OrganizationID).Scan(&status, &poNo, &brID); err != nil {
			return domain.NewNotFoundError("purchase order")
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "SUBMITTED" {
			return domain.NewConflictError(domain.CodeInvalidState, "only SUBMITTED purchase orders can be rejected")
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='REJECTED', rejection_reason=$1 WHERE id=$2`, reason, poID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "REJECT", "PURCHASE_ORDER", &poID, poNo, map[string]string{"status": status}, map[string]string{"status": "REJECTED", "reason": reason})
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) CancelOrClosePurchaseOrder(ctx context.Context, auth *domain.AuthContext, poID uuid.UUID, closeMode bool, reason string) (*domain.PurchaseOrder, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, poNo string
		var brID, whID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, po_number, branch_id, warehouse_id FROM purchase_orders WHERE id=$1 AND organization_id=$2 FOR UPDATE`, poID, auth.OrganizationID).Scan(&status, &poNo, &brID, &whID); err != nil {
			return domain.NewNotFoundError("purchase order")
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}

		if closeMode {
			if status != "FULLY_RECEIVED" && status != "PARTIALLY_RECEIVED" {
				return domain.NewConflictError(domain.CodeInvalidState, "only FULLY_RECEIVED or PARTIALLY_RECEIVED purchase orders can be closed")
			}
			// Release any remaining incoming_qty on short-close
			if status == "PARTIALLY_RECEIVED" {
				if err := s.releaseRemainingIncomingTx(ctx, tx, auth, poID, poNo, brID, whID, "Purchase order short-closed"); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='CLOSED', closed_by=$1, closed_at=NOW() WHERE id=$2`, auth.UserID, poID); err != nil {
				return err
			}
			return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "CLOSE", "PURCHASE_ORDER", &poID, poNo, map[string]string{"status": status}, map[string]string{"status": "CLOSED", "reason": reason})
		}

		// Cancel mode
		if strings.TrimSpace(reason) == "" {
			return domain.NewValidationError("cancellation reason is required")
		}
		if status != "DRAFT" && status != "SUBMITTED" && status != "APPROVED" {
			return domain.NewConflictError(domain.CodeInvalidState, "cannot cancel purchase order in status "+status)
		}
		if status == "APPROVED" {
			var hasGRN bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM goods_received_notes WHERE purchase_order_id = $1 AND status = 'POSTED')`, poID).Scan(&hasGRN); err != nil {
				return err
			}
			if hasGRN {
				return domain.NewConflictError(domain.CodeInvalidState, "cannot cancel an approved purchase order with posted GRNs; close it instead")
			}
			if err := s.releaseRemainingIncomingTx(ctx, tx, auth, poID, poNo, brID, whID, "Purchase order cancelled: "+reason); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='CANCELLED', cancellation_reason=$1 WHERE id=$2`, reason, poID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "CANCEL", "PURCHASE_ORDER", &poID, poNo, map[string]string{"status": status}, map[string]string{"status": "CANCELLED", "reason": reason})
	})
	if err != nil {
		return nil, err
	}
	return s.GetPurchaseOrder(ctx, auth, poID)
}

func (s *PurchaseOrderService) releaseRemainingIncomingTx(ctx context.Context, tx pgx.Tx, auth *domain.AuthContext, poID uuid.UUID, poNo string, brID, whID uuid.UUID, reason string) error {
	rows, err := tx.Query(ctx, `
		SELECT poi.product_id, p.sku, (poi.base_ordered_qty - poi.received_base_qty) AS rem, poi.unit_cost
		FROM purchase_order_items poi
		JOIN products p ON p.id = poi.product_id
		WHERE poi.purchase_order_id = $1 AND (poi.base_ordered_qty - poi.received_base_qty) > 0
		ORDER BY poi.product_id ASC, poi.id ASC
		FOR UPDATE OF poi
	`, poID)
	if err != nil {
		return err
	}
	type remLine struct {
		prodID   uuid.UUID
		sku      string
		rem      decimal.Decimal
		unitCost decimal.Decimal
	}
	var list []remLine
	for rows.Next() {
		var r remLine
		if err := rows.Scan(&r.prodID, &r.sku, &r.rem, &r.unitCost); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()

	for _, r := range list {
		if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
			Key: BalanceKey{
				OrganizationID: auth.OrganizationID,
				BranchID:       brID,
				WarehouseID:    whID,
				ProductID:      r.prodID,
			},
			SKU:             r.sku,
			TransactionType: "PO_INCOMING_RELEASE",
			BalanceBucket:   "INCOMING",
			Delta:           r.rem.Neg(),
			UnitCost:        r.unitCost,
			ReferenceType:   "PURCHASE_ORDER",
			ReferenceID:     &poID,
			ReferenceNumber: poNo,
			Reason:          reason,
			CreatedBy:       auth.UserID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *PurchaseOrderService) validatePORefsTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, req PurchaseOrderRequest) error {
	var supStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM suppliers WHERE id = $1 AND organization_id = $2`, req.SupplierID, orgID).Scan(&supStatus); err != nil {
		return domain.NewNotFoundError("supplier")
	}
	if supStatus != "ACTIVE" {
		return domain.NewValidationError("cannot create purchase order for supplier with status " + supStatus)
	}
	var whBranch uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, req.WarehouseID, orgID).Scan(&whBranch); err != nil {
		return domain.NewNotFoundError("warehouse")
	}
	if whBranch != req.BranchID {
		return domain.NewValidationError("destination warehouse does not belong to selected branch")
	}
	return nil
}

func (s *PurchaseOrderService) computePOLinesTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, inputs []PurchaseOrderItemInput) ([]domain.PurchaseOrderItem, decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	var out []domain.PurchaseOrderItem
	subtotal := decimal.Zero
	discountTotal := decimal.Zero
	taxTotal := decimal.Zero
	grandTotal := decimal.Zero
	hundred := decimal.NewFromInt(100)

	for _, in := range inputs {
		if in.OrderedQty.LessThanOrEqual(decimal.Zero) {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, domain.NewValidationError("ordered_qty must be greater than zero")
		}
		if in.UnitCost.IsNegative() || in.DiscountPct.IsNegative() || in.DiscountPct.GreaterThan(hundred) || in.TaxRate.IsNegative() || in.TaxRate.GreaterThan(hundred) {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, domain.NewValidationError("invalid unit cost, discount, or tax rate")
		}
		var baseUnitID uuid.UUID
		var defaultPrice, defaultTax decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT base_unit_id, purchase_price, tax_rate FROM products WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, in.ProductID, orgID).Scan(&baseUnitID, &defaultPrice, &defaultTax); err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, domain.NewNotFoundError("active product")
		}
		unitID := baseUnitID
		if in.UnitID != nil {
			unitID = *in.UnitID
		}
		factor := decimal.NewFromInt(1)
		if unitID != baseUnitID {
			err := tx.QueryRow(ctx, `
				SELECT conversion_factor FROM unit_conversions
				WHERE organization_id = $1 AND from_unit_id = $2 AND to_unit_id = $3
				  AND (product_id = $4 OR product_id IS NULL)
				ORDER BY product_id NULLS LAST
				LIMIT 1
			`, orgID, unitID, baseUnitID, in.ProductID).Scan(&factor)
			if err != nil {
				return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, domain.NewValidationError("no unit conversion configured for the selected product unit")
			}
		}
		unitCost := in.UnitCost
		if unitCost.IsZero() && defaultPrice.IsPositive() {
			unitCost = defaultPrice.Mul(factor).Round(4)
		}
		taxRate := in.TaxRate
		if taxRate.IsZero() && defaultTax.IsPositive() {
			taxRate = defaultTax
		}

		baseOrdered := in.OrderedQty.Mul(factor).Round(4)
		lineSub := in.OrderedQty.Mul(unitCost).Round(4)
		lineDisc := lineSub.Mul(in.DiscountPct).Div(hundred).Round(4)
		taxable := lineSub.Sub(lineDisc)
		lineTax := taxable.Mul(taxRate).Div(hundred).Round(4)
		lineTotal := taxable.Add(lineTax).Round(4)

		subtotal = subtotal.Add(lineSub)
		discountTotal = discountTotal.Add(lineDisc)
		taxTotal = taxTotal.Add(lineTax)
		grandTotal = grandTotal.Add(lineTotal)

		out = append(out, domain.PurchaseOrderItem{
			ProductID:        in.ProductID,
			UnitID:           unitID,
			ConversionFactor: factor,
			OrderedQty:       in.OrderedQty,
			BaseOrderedQty:   baseOrdered,
			UnitCost:         unitCost,
			DiscountPct:      in.DiscountPct,
			TaxRate:          taxRate,
			LineTotal:        lineTotal,
			Notes:            in.Notes,
		})
	}
	return out, subtotal.Round(2), discountTotal.Round(2), taxTotal.Round(2), grandTotal.Round(2), nil
}
