package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type SupplierService struct {
	pool *pgxpool.Pool
}

func NewSupplierService(pool *pgxpool.Pool) *SupplierService {
	return &SupplierService{pool: pool}
}

type SupplierRequest struct {
	SupplierCode  string `json:"supplier_code" validate:"required,min=2,max=50"`
	BusinessName  string `json:"business_name" validate:"required,min=2,max=255"`
	ContactPerson string `json:"contact_person"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Address       string `json:"address"`
	City          string `json:"city"`
	Country       string `json:"country"`
	TaxID         string `json:"tax_id"`
	PaymentTerms  string `json:"payment_terms"`
	LeadTimeDays  int    `json:"lead_time_days"`
	Status        string `json:"status" validate:"required,oneof=ACTIVE INACTIVE BLOCKED"`
	Notes         string `json:"notes"`
}

type SupplierProductRequest struct {
	ProductID    uuid.UUID       `json:"product_id" validate:"required"`
	SupplierSKU  string          `json:"supplier_sku"`
	UnitCost     decimal.Decimal `json:"unit_cost"`
	MinOrderQty  decimal.Decimal `json:"min_order_qty"`
	LeadTimeDays int             `json:"lead_time_days"`
	IsPreferred  bool            `json:"is_preferred"`
	Notes        string          `json:"notes"`
}

type SupplierDetails struct {
	Supplier       domain.Supplier          `json:"supplier"`
	Products       []domain.SupplierProduct `json:"products"`
	PurchaseOrders []domain.PurchaseOrder   `json:"purchase_orders"`
}

func (s *SupplierService) ListSuppliers(ctx context.Context, orgID uuid.UUID, status string, p domain.PaginationParams) (domain.PageResult[domain.Supplier], error) {
	p.Normalize()
	where := []string{"sup.organization_id = $1"}
	args := []any{orgID}
	idx := 2
	if status != "" {
		where = append(where, fmt.Sprintf("sup.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	if p.Search != "" {
		where = append(where, fmt.Sprintf("(sup.business_name ILIKE $%d OR sup.supplier_code ILIKE $%d OR sup.contact_person ILIKE $%d OR sup.email ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+p.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM suppliers sup WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.Supplier]{}, err
	}

	q := fmt.Sprintf(`
		SELECT sup.id, sup.organization_id, sup.supplier_code, sup.business_name, sup.contact_person,
			sup.email, sup.phone, sup.address, sup.city, sup.country, sup.tax_id, sup.payment_terms,
			sup.lead_time_days, sup.status, sup.notes,
			COALESCE(SUM(po.grand_total) FILTER (WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED','FULLY_RECEIVED','CLOSED')), 0) AS total_procurement_value,
			COUNT(po.id) FILTER (WHERE po.status IN ('SUBMITTED','APPROVED','PARTIALLY_RECEIVED')) AS outstanding_po_count,
			COALESCE(SUM(po.grand_total) FILTER (WHERE po.status IN ('SUBMITTED','APPROVED','PARTIALLY_RECEIVED')), 0) AS outstanding_po_value,
			sup.created_at, sup.updated_at
		FROM suppliers sup
		LEFT JOIN purchase_orders po ON po.supplier_id = sup.id
		WHERE %s
		GROUP BY sup.id
		ORDER BY sup.business_name ASC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, p.PageSize, p.Offset())

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.Supplier]{}, err
	}
	defer rows.Close()

	var list []domain.Supplier
	for rows.Next() {
		var sup domain.Supplier
		if err := rows.Scan(
			&sup.ID, &sup.OrganizationID, &sup.SupplierCode, &sup.BusinessName, &sup.ContactPerson,
			&sup.Email, &sup.Phone, &sup.Address, &sup.City, &sup.Country, &sup.TaxID, &sup.PaymentTerms,
			&sup.LeadTimeDays, &sup.Status, &sup.Notes,
			&sup.TotalProcurementVal, &sup.OutstandingPOCount, &sup.OutstandingPOValue,
			&sup.CreatedAt, &sup.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.Supplier]{}, err
		}
		list = append(list, sup)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (s *SupplierService) GetSupplierDetails(ctx context.Context, auth *domain.AuthContext, supplierID uuid.UUID) (*SupplierDetails, error) {
	var sup domain.Supplier
	err := s.pool.QueryRow(ctx, `
		SELECT sup.id, sup.organization_id, sup.supplier_code, sup.business_name, sup.contact_person,
			sup.email, sup.phone, sup.address, sup.city, sup.country, sup.tax_id, sup.payment_terms,
			sup.lead_time_days, sup.status, sup.notes,
			COALESCE(SUM(po.grand_total) FILTER (WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED','FULLY_RECEIVED','CLOSED')), 0),
			COUNT(po.id) FILTER (WHERE po.status IN ('SUBMITTED','APPROVED','PARTIALLY_RECEIVED')),
			COALESCE(SUM(po.grand_total) FILTER (WHERE po.status IN ('SUBMITTED','APPROVED','PARTIALLY_RECEIVED')), 0),
			sup.created_at, sup.updated_at
		FROM suppliers sup
		LEFT JOIN purchase_orders po ON po.supplier_id = sup.id
		WHERE sup.id = $1 AND sup.organization_id = $2
		GROUP BY sup.id
	`, supplierID, auth.OrganizationID).Scan(
		&sup.ID, &sup.OrganizationID, &sup.SupplierCode, &sup.BusinessName, &sup.ContactPerson,
		&sup.Email, &sup.Phone, &sup.Address, &sup.City, &sup.Country, &sup.TaxID, &sup.PaymentTerms,
		&sup.LeadTimeDays, &sup.Status, &sup.Notes,
		&sup.TotalProcurementVal, &sup.OutstandingPOCount, &sup.OutstandingPOValue,
		&sup.CreatedAt, &sup.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("supplier")
		}
		return nil, err
	}

	details := &SupplierDetails{
		Supplier:       sup,
		Products:       []domain.SupplierProduct{},
		PurchaseOrders: []domain.PurchaseOrder{},
	}

	pRows, err := s.pool.Query(ctx, `
		SELECT sp.id, sp.organization_id, sp.supplier_id, sp.product_id, p.sku, p.name,
			sp.supplier_sku, sp.unit_cost, sp.min_order_qty, sp.lead_time_days, sp.is_preferred, sp.notes,
			sp.created_at, sp.updated_at
		FROM supplier_products sp
		JOIN products p ON p.id = sp.product_id
		WHERE sp.supplier_id = $1
		ORDER BY p.name ASC
	`, supplierID)
	if err != nil {
		return nil, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var sp domain.SupplierProduct
		if err := pRows.Scan(&sp.ID, &sp.OrganizationID, &sp.SupplierID, &sp.ProductID, &sp.ProductSKU, &sp.ProductName,
			&sp.SupplierSKU, &sp.UnitCost, &sp.MinOrderQty, &sp.LeadTimeDays, &sp.IsPreferred, &sp.Notes,
			&sp.CreatedAt, &sp.UpdatedAt); err != nil {
			return nil, err
		}
		details.Products = append(details.Products, sp)
	}

	poWhere := "po.supplier_id = $1 AND po.organization_id = $2"
	poArgs := []any{supplierID, auth.OrganizationID}
	if !auth.AllBranchesAccess {
		poWhere += " AND po.branch_id = ANY($3)"
		poArgs = append(poArgs, auth.AllowedBranchIDs)
	}

	poRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT po.id, po.organization_id, po.po_number, po.supplier_id, sup.business_name,
			po.branch_id, b.name, po.warehouse_id, w.name, po.order_date::text, po.expected_delivery_date::text,
			(po.expected_delivery_date IS NOT NULL AND po.expected_delivery_date < CURRENT_DATE AND po.status IN ('APPROVED','PARTIALLY_RECEIVED')),
			po.currency, po.subtotal, po.discount_total, po.tax_total, po.grand_total, po.status, po.notes,
			po.created_by, po.created_at, po.updated_at
		FROM purchase_orders po
		JOIN suppliers sup ON sup.id = po.supplier_id
		JOIN branches b ON b.id = po.branch_id
		JOIN warehouses w ON w.id = po.warehouse_id
		WHERE %s
		ORDER BY po.order_date DESC, po.created_at DESC
		LIMIT 50
	`, poWhere), poArgs...)
	if err != nil {
		return nil, err
	}
	defer poRows.Close()
	for poRows.Next() {
		var po domain.PurchaseOrder
		if err := poRows.Scan(
			&po.ID, &po.OrganizationID, &po.PONumber, &po.SupplierID, &po.SupplierName,
			&po.BranchID, &po.BranchName, &po.WarehouseID, &po.WarehouseName, &po.OrderDate, &po.ExpectedDeliveryDate,
			&po.IsOverdue, &po.Currency, &po.Subtotal, &po.DiscountTotal, &po.TaxTotal, &po.GrandTotal, &po.Status, &po.Notes,
			&po.CreatedBy, &po.CreatedAt, &po.UpdatedAt,
		); err != nil {
			return nil, err
		}
		details.PurchaseOrders = append(details.PurchaseOrders, po)
	}

	return details, nil
}

func (s *SupplierService) CreateSupplier(ctx context.Context, auth *domain.AuthContext, req SupplierRequest) (*domain.Supplier, error) {
	if req.LeadTimeDays < 0 {
		return nil, domain.NewValidationError("lead_time_days must be non-negative")
	}
	if req.PaymentTerms == "" {
		req.PaymentTerms = "NET_30"
	}
	var supID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO suppliers (organization_id, supplier_code, business_name, contact_person, email, phone, address, city, country, tax_id, payment_terms, lead_time_days, status, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id
		`, auth.OrganizationID, strings.ToUpper(strings.TrimSpace(req.SupplierCode)), req.BusinessName, req.ContactPerson,
			req.Email, req.Phone, req.Address, req.City, req.Country, req.TaxID, req.PaymentTerms, req.LeadTimeDays, req.Status, req.Notes).Scan(&supID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "supplier code already exists")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CREATE", "SUPPLIER", &supID, req.SupplierCode, nil, req)
	})
	if err != nil {
		return nil, err
	}
	det, err := s.GetSupplierDetails(ctx, auth, supID)
	if err != nil {
		return nil, err
	}
	return &det.Supplier, nil
}

func (s *SupplierService) UpdateSupplier(ctx context.Context, auth *domain.AuthContext, supplierID uuid.UUID, req SupplierRequest) (*domain.Supplier, error) {
	det, err := s.GetSupplierDetails(ctx, auth, supplierID)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE suppliers SET supplier_code=$1, business_name=$2, contact_person=$3, email=$4, phone=$5,
				address=$6, city=$7, country=$8, tax_id=$9, payment_terms=$10, lead_time_days=$11, status=$12, notes=$13
			WHERE id=$14 AND organization_id=$15
		`, strings.ToUpper(strings.TrimSpace(req.SupplierCode)), req.BusinessName, req.ContactPerson, req.Email, req.Phone,
			req.Address, req.City, req.Country, req.TaxID, req.PaymentTerms, req.LeadTimeDays, req.Status, req.Notes, supplierID, auth.OrganizationID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPDATE", "SUPPLIER", &supplierID, req.SupplierCode, det.Supplier, req)
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.GetSupplierDetails(ctx, auth, supplierID)
	if err != nil {
		return nil, err
	}
	return &updated.Supplier, nil
}

func (s *SupplierService) UpsertSupplierProduct(ctx context.Context, auth *domain.AuthContext, supplierID uuid.UUID, req SupplierProductRequest) (*domain.SupplierProduct, error) {
	if req.UnitCost.IsNegative() || req.MinOrderQty.IsNegative() || req.LeadTimeDays < 0 {
		return nil, domain.NewValidationError("cost, min order quantity, and lead time must be non-negative")
	}
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if req.IsPreferred {
			if _, err := tx.Exec(ctx, `UPDATE supplier_products SET is_preferred = FALSE WHERE organization_id = $1 AND product_id = $2`, auth.OrganizationID, req.ProductID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO supplier_products (organization_id, supplier_id, product_id, supplier_sku, unit_cost, min_order_qty, lead_time_days, is_preferred, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (supplier_id, product_id)
			DO UPDATE SET supplier_sku=$4, unit_cost=$5, min_order_qty=$6, lead_time_days=$7, is_preferred=$8, notes=$9
		`, auth.OrganizationID, supplierID, req.ProductID, req.SupplierSKU, req.UnitCost, req.MinOrderQty, req.LeadTimeDays, req.IsPreferred, req.Notes); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPSERT_SUPPLIER_PRODUCT", "SUPPLIER", &supplierID, req.SupplierSKU, nil, req)
	})
	if err != nil {
		return nil, err
	}
	det, err := s.GetSupplierDetails(ctx, auth, supplierID)
	if err != nil {
		return nil, err
	}
	for _, p := range det.Products {
		if p.ProductID == req.ProductID {
			return &p, nil
		}
	}
	return nil, domain.NewNotFoundError("supplier product")
}
