package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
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

type CatalogService struct {
	pool *pgxpool.Pool
}

func NewCatalogService(pool *pgxpool.Pool) *CatalogService {
	return &CatalogService{pool: pool}
}

type CategoryRequest struct {
	ParentID    *uuid.UUID `json:"parent_id"`
	Code        string     `json:"code" validate:"required,min=1,max=40"`
	Name        string     `json:"name" validate:"required,min=1,max=150"`
	Description string     `json:"description"`
	IsActive    *bool      `json:"is_active"`
}

func (s *CatalogService) ListCategories(ctx context.Context, orgID uuid.UUID) ([]domain.ProductCategory, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.organization_id, c.parent_id, COALESCE(p.name, ''), c.code, c.name, c.description, c.is_active, c.created_at, c.updated_at
		FROM product_categories c
		LEFT JOIN product_categories p ON p.id = c.parent_id
		WHERE c.organization_id = $1
		ORDER BY c.parent_id NULLS FIRST, c.name ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ProductCategory{}
	for rows.Next() {
		var c domain.ProductCategory
		if err := rows.Scan(&c.ID, &c.OrganizationID, &c.ParentID, &c.ParentName, &c.Code, &c.Name, &c.Description, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *CatalogService) CreateCategory(ctx context.Context, auth *domain.AuthContext, req CategoryRequest) (*domain.ProductCategory, error) {
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var id uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO product_categories (organization_id, parent_id, code, name, description, is_active)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id
		`, auth.OrganizationID, req.ParentID, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.Description, isActive).Scan(&id); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "category code already exists")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CREATE", "CATEGORY", &id, req.Code, nil, req)
	})
	if err != nil {
		return nil, err
	}
	cats, err := s.ListCategories(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, domain.NewNotFoundError("category")
}

type UnitRequest struct {
	Code            string `json:"code" validate:"required,min=1,max=20"`
	Name            string `json:"name" validate:"required,min=1,max=80"`
	PrecisionDigits int16  `json:"precision_digits" validate:"min=0,max=6"`
}

func (s *CatalogService) ListUnits(ctx context.Context, orgID uuid.UUID) ([]domain.ProductUnit, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organization_id, code, name, precision_digits, created_at
		FROM product_units WHERE organization_id = $1 ORDER BY code ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ProductUnit{}
	for rows.Next() {
		var u domain.ProductUnit
		if err := rows.Scan(&u.ID, &u.OrganizationID, &u.Code, &u.Name, &u.PrecisionDigits, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *CatalogService) CreateUnit(ctx context.Context, auth *domain.AuthContext, req UnitRequest) (*domain.ProductUnit, error) {
	var id uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO product_units (organization_id, code, name, precision_digits)
			VALUES ($1, $2, $3, $4) RETURNING id
		`, auth.OrganizationID, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.PrecisionDigits).Scan(&id)
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.NewConflictError(domain.CodeConflict, "unit code already exists")
		}
		return nil, err
	}
	units, err := s.ListUnits(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	for _, u := range units {
		if u.ID == id {
			return &u, nil
		}
	}
	return nil, domain.NewNotFoundError("unit")
}

type UnitConversionRequest struct {
	ProductID        *uuid.UUID      `json:"product_id"`
	FromUnitID       uuid.UUID       `json:"from_unit_id" validate:"required"`
	ToUnitID         uuid.UUID       `json:"to_unit_id" validate:"required"`
	ConversionFactor decimal.Decimal `json:"conversion_factor" validate:"required"`
}

func (s *CatalogService) ListUnitConversions(ctx context.Context, orgID uuid.UUID, productID *uuid.UUID) ([]domain.UnitConversion, error) {
	q := `
		SELECT uc.id, uc.organization_id, uc.product_id, uc.from_unit_id, fu.code, uc.to_unit_id, tu.code, uc.conversion_factor, uc.created_at
		FROM unit_conversions uc
		JOIN product_units fu ON fu.id = uc.from_unit_id
		JOIN product_units tu ON tu.id = uc.to_unit_id
		WHERE uc.organization_id = $1
	`
	args := []any{orgID}
	if productID != nil {
		q += ` AND (uc.product_id IS NULL OR uc.product_id = $2)`
		args = append(args, *productID)
	}
	q += ` ORDER BY uc.created_at DESC`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.UnitConversion{}
	for rows.Next() {
		var c domain.UnitConversion
		if err := rows.Scan(&c.ID, &c.OrganizationID, &c.ProductID, &c.FromUnitID, &c.FromUnitCode, &c.ToUnitID, &c.ToUnitCode, &c.ConversionFactor, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *CatalogService) CreateUnitConversion(ctx context.Context, auth *domain.AuthContext, req UnitConversionRequest) (*domain.UnitConversion, error) {
	if req.ConversionFactor.LessThanOrEqual(decimal.Zero) {
		return nil, domain.NewValidationError("conversion_factor must be greater than zero")
	}
	var id uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO unit_conversions (organization_id, product_id, from_unit_id, to_unit_id, conversion_factor)
			VALUES ($1, $2, $3, $4, $5) RETURNING id
		`, auth.OrganizationID, req.ProductID, req.FromUnitID, req.ToUnitID, req.ConversionFactor).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.ListUnitConversions(ctx, auth.OrganizationID, req.ProductID)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, domain.NewNotFoundError("unit conversion")
}

// Products

type ProductRequest struct {
	CategoryID    *uuid.UUID      `json:"category_id"`
	SubcategoryID *uuid.UUID      `json:"subcategory_id"`
	BaseUnitID    uuid.UUID       `json:"base_unit_id" validate:"required"`
	SKU           string          `json:"sku" validate:"required,min=1,max=80"`
	Barcode       string          `json:"barcode"`
	Name          string          `json:"name" validate:"required,min=1,max=255"`
	Brand         string          `json:"brand"`
	Description   string          `json:"description"`
	ImageURL      string          `json:"image_url"`
	PurchasePrice decimal.Decimal `json:"purchase_price"`
	SellingPrice  decimal.Decimal `json:"selling_price"`
	TaxRate       decimal.Decimal `json:"tax_rate"`
	MinStockLevel decimal.Decimal `json:"min_stock_level"`
	ReorderPoint  decimal.Decimal `json:"reorder_point"`
	MaxStockLevel decimal.Decimal `json:"max_stock_level"`
	SafetyStock   decimal.Decimal `json:"safety_stock"`
	LeadTimeDays  int             `json:"lead_time_days"`
	TrackBatch    bool            `json:"track_batch"`
	TrackExpiry   bool            `json:"track_expiry"`
	TrackSerial   bool            `json:"track_serial"`
	IsActive      *bool           `json:"is_active"`
}

type ProductFilter struct {
	OrganizationID uuid.UUID
	CategoryID     *uuid.UUID
	Brand          string
	ActiveOnly     *bool
	Pagination     domain.PaginationParams
}

func (s *CatalogService) ListProducts(ctx context.Context, auth *domain.AuthContext, f ProductFilter) (domain.PageResult[domain.Product], error) {
	f.Pagination.Normalize()
	where := []string{"p.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if f.CategoryID != nil {
		where = append(where, fmt.Sprintf("(p.category_id = $%d OR p.subcategory_id = $%d)", idx, idx))
		args = append(args, *f.CategoryID)
		idx++
	}
	if f.Brand != "" {
		where = append(where, fmt.Sprintf("LOWER(p.brand) = LOWER($%d)", idx))
		args = append(args, f.Brand)
		idx++
	}
	if f.ActiveOnly != nil {
		where = append(where, fmt.Sprintf("p.is_active = $%d", idx))
		args = append(args, *f.ActiveOnly)
		idx++
	}
	if f.Pagination.Search != "" {
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR p.sku ILIKE $%d OR p.barcode ILIKE $%d OR p.brand ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+f.Pagination.Search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM products p WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.Product]{}, err
	}

	branchFilter := ""
	if !auth.AllBranchesAccess {
		branchFilter = fmt.Sprintf("AND ib.branch_id = ANY($%d)", idx)
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}

	q := fmt.Sprintf(`
		SELECT p.id, p.organization_id, p.category_id, COALESCE(c.name, ''), p.subcategory_id, COALESCE(sc.name, ''),
			p.base_unit_id, u.code, u.name, p.sku, p.barcode, p.name, p.brand, p.description, p.image_url,
			p.purchase_price, p.selling_price, p.tax_rate, p.min_stock_level, p.reorder_point,
			p.max_stock_level, p.safety_stock, p.lead_time_days, p.track_batch, p.track_expiry, p.track_serial, p.is_active,
			COALESCE(SUM(ib.on_hand_qty), 0) AS total_on_hand,
			COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0) AS total_available,
			COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0) AS stock_value,
			p.created_at, p.updated_at
		FROM products p
		JOIN product_units u ON u.id = p.base_unit_id
		LEFT JOIN product_categories c ON c.id = p.category_id
		LEFT JOIN product_categories sc ON sc.id = p.subcategory_id
		LEFT JOIN inventory_balances ib ON ib.product_id = p.id %s
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE %s
		GROUP BY p.id, c.name, sc.name, u.code, u.name
		ORDER BY p.name ASC
		LIMIT $%d OFFSET $%d
	`, branchFilter, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.Product]{}, err
	}
	defer rows.Close()

	var items []domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(
			&p.ID, &p.OrganizationID, &p.CategoryID, &p.CategoryName, &p.SubcategoryID, &p.SubcategoryName,
			&p.BaseUnitID, &p.BaseUnitCode, &p.BaseUnitName, &p.SKU, &p.Barcode, &p.Name, &p.Brand, &p.Description, &p.ImageURL,
			&p.PurchasePrice, &p.SellingPrice, &p.TaxRate, &p.MinStockLevel, &p.ReorderPoint,
			&p.MaxStockLevel, &p.SafetyStock, &p.LeadTimeDays, &p.TrackBatch, &p.TrackExpiry, &p.TrackSerial, &p.IsActive,
			&p.TotalOnHand, &p.TotalAvailable, &p.StockValue, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.Product]{}, err
		}
		items = append(items, p)
	}
	return domain.NewPageResult(items, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}

func (s *CatalogService) GetProduct(ctx context.Context, auth *domain.AuthContext, productID uuid.UUID) (*domain.Product, error) {
	branchFilter := ""
	args := []any{productID, auth.OrganizationID}
	if !auth.AllBranchesAccess {
		branchFilter = "AND ib.branch_id = ANY($3)"
		args = append(args, auth.AllowedBranchIDs)
	}
	var p domain.Product
	err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT p.id, p.organization_id, p.category_id, COALESCE(c.name, ''), p.subcategory_id, COALESCE(sc.name, ''),
			p.base_unit_id, u.code, u.name, p.sku, p.barcode, p.name, p.brand, p.description, p.image_url,
			p.purchase_price, p.selling_price, p.tax_rate, p.min_stock_level, p.reorder_point,
			p.max_stock_level, p.safety_stock, p.lead_time_days, p.track_batch, p.track_expiry, p.track_serial, p.is_active,
			COALESCE(SUM(ib.on_hand_qty), 0),
			COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0),
			COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0),
			p.created_at, p.updated_at
		FROM products p
		JOIN product_units u ON u.id = p.base_unit_id
		LEFT JOIN product_categories c ON c.id = p.category_id
		LEFT JOIN product_categories sc ON sc.id = p.subcategory_id
		LEFT JOIN inventory_balances ib ON ib.product_id = p.id %s
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE p.id = $1 AND p.organization_id = $2
		GROUP BY p.id, c.name, sc.name, u.code, u.name
	`, branchFilter), args...).Scan(
		&p.ID, &p.OrganizationID, &p.CategoryID, &p.CategoryName, &p.SubcategoryID, &p.SubcategoryName,
		&p.BaseUnitID, &p.BaseUnitCode, &p.BaseUnitName, &p.SKU, &p.Barcode, &p.Name, &p.Brand, &p.Description, &p.ImageURL,
		&p.PurchasePrice, &p.SellingPrice, &p.TaxRate, &p.MinStockLevel, &p.ReorderPoint,
		&p.MaxStockLevel, &p.SafetyStock, &p.LeadTimeDays, &p.TrackBatch, &p.TrackExpiry, &p.TrackSerial, &p.IsActive,
		&p.TotalOnHand, &p.TotalAvailable, &p.StockValue, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("product")
		}
		return nil, err
	}
	return &p, nil
}

func (s *CatalogService) CreateProduct(ctx context.Context, auth *domain.AuthContext, req ProductRequest) (*domain.Product, error) {
	if err := validateProductRequest(&req); err != nil {
		return nil, err
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var productID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO products (
				organization_id, category_id, subcategory_id, base_unit_id, sku, barcode, name, brand, description, image_url,
				purchase_price, selling_price, tax_rate, min_stock_level, reorder_point, max_stock_level, safety_stock, lead_time_days,
				track_batch, track_expiry, track_serial, is_active
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
			RETURNING id
		`, auth.OrganizationID, req.CategoryID, req.SubcategoryID, req.BaseUnitID,
			strings.ToUpper(strings.TrimSpace(req.SKU)), strings.TrimSpace(req.Barcode), strings.TrimSpace(req.Name),
			strings.TrimSpace(req.Brand), req.Description, req.ImageURL,
			req.PurchasePrice, req.SellingPrice, req.TaxRate, req.MinStockLevel, req.ReorderPoint, req.MaxStockLevel, req.SafetyStock, req.LeadTimeDays,
			req.TrackBatch, req.TrackExpiry, req.TrackSerial, isActive).Scan(&productID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "product SKU or barcode already exists in this organization")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CREATE", "PRODUCT", &productID, req.SKU, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetProduct(ctx, auth, productID)
}

func (s *CatalogService) UpdateProduct(ctx context.Context, auth *domain.AuthContext, productID uuid.UUID, req ProductRequest) (*domain.Product, error) {
	if err := validateProductRequest(&req); err != nil {
		return nil, err
	}
	existing, err := s.GetProduct(ctx, auth, productID)
	if err != nil {
		return nil, err
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE products SET
				category_id=$1, subcategory_id=$2, base_unit_id=$3, sku=$4, barcode=$5, name=$6, brand=$7, description=$8, image_url=$9,
				purchase_price=$10, selling_price=$11, tax_rate=$12, min_stock_level=$13, reorder_point=$14, max_stock_level=$15,
				safety_stock=$16, lead_time_days=$17, track_batch=$18, track_expiry=$19, track_serial=$20, is_active=$21
			WHERE id=$22 AND organization_id=$23
		`, req.CategoryID, req.SubcategoryID, req.BaseUnitID,
			strings.ToUpper(strings.TrimSpace(req.SKU)), strings.TrimSpace(req.Barcode), strings.TrimSpace(req.Name),
			strings.TrimSpace(req.Brand), req.Description, req.ImageURL,
			req.PurchasePrice, req.SellingPrice, req.TaxRate, req.MinStockLevel, req.ReorderPoint, req.MaxStockLevel,
			req.SafetyStock, req.LeadTimeDays, req.TrackBatch, req.TrackExpiry, req.TrackSerial, isActive, productID, auth.OrganizationID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "product SKU or barcode already exists")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPDATE", "PRODUCT", &productID, req.SKU, existing, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetProduct(ctx, auth, productID)
}

func (s *CatalogService) ArchiveProduct(ctx context.Context, auth *domain.AuthContext, productID uuid.UUID, active bool) (*domain.Product, error) {
	existing, err := s.GetProduct(ctx, auth, productID)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE products SET is_active=$1 WHERE id=$2 AND organization_id=$3`, active, productID, auth.OrganizationID); err != nil {
			return err
		}
		action := "ARCHIVE"
		if active {
			action = "ACTIVATE"
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, action, "PRODUCT", &productID, existing.SKU, map[string]bool{"is_active": existing.IsActive}, map[string]bool{"is_active": active})
	})
	if err != nil {
		return nil, err
	}
	return s.GetProduct(ctx, auth, productID)
}

type ImportCSVResult struct {
	Imported int      `json:"imported"`
	Errors   []string `json:"errors"`
}

func (s *CatalogService) ImportProductsCSV(ctx context.Context, auth *domain.AuthContext, r io.Reader) (*ImportCSVResult, error) {
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true
	headers, err := reader.Read()
	if err != nil {
		return nil, domain.NewValidationError("invalid CSV file or missing header row")
	}
	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, reqCol := range []string{"sku", "name", "unit_code"} {
		if _, ok := colIdx[reqCol]; !ok {
			return nil, domain.NewValidationError("CSV missing required column: " + reqCol)
		}
	}

	units, err := s.ListUnits(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	unitByCode := make(map[string]uuid.UUID, len(units))
	for _, u := range units {
		unitByCode[strings.ToUpper(u.Code)] = u.ID
	}

	cats, err := s.ListCategories(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	catByCode := make(map[string]uuid.UUID, len(cats))
	for _, c := range cats {
		catByCode[strings.ToUpper(c.Code)] = c.ID
	}

	res := &ImportCSVResult{}
	rowNum := 1
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		rowNum++
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("row %d: %v", rowNum, err))
			continue
		}
		getCol := func(name string) string {
			if idx, ok := colIdx[name]; ok && idx < len(rec) {
				return strings.TrimSpace(rec[idx])
			}
			return ""
		}

		unitID, ok := unitByCode[strings.ToUpper(getCol("unit_code"))]
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("row %d: unknown unit_code '%s'", rowNum, getCol("unit_code")))
			continue
		}
		var catID *uuid.UUID
		if cCode := strings.ToUpper(getCol("category_code")); cCode != "" {
			if cid, ok := catByCode[cCode]; ok {
				catID = &cid
			}
		}

		parseDec := func(name string) decimal.Decimal {
			v := getCol(name)
			if v == "" {
				return decimal.Zero
			}
			d, err := decimal.NewFromString(v)
			if err != nil {
				return decimal.Zero
			}
			return d
		}
		parseBool := func(name string) bool {
			b, _ := strconv.ParseBool(strings.ToLower(getCol(name)))
			return b
		}
		leadTime, _ := strconv.Atoi(getCol("lead_time_days"))
		if leadTime <= 0 {
			leadTime = 7
		}

		req := ProductRequest{
			CategoryID:    catID,
			BaseUnitID:    unitID,
			SKU:           getCol("sku"),
			Barcode:       getCol("barcode"),
			Name:          getCol("name"),
			Brand:         getCol("brand"),
			Description:   getCol("description"),
			PurchasePrice: parseDec("purchase_price"),
			SellingPrice:  parseDec("selling_price"),
			TaxRate:       parseDec("tax_rate"),
			MinStockLevel: parseDec("min_stock_level"),
			ReorderPoint:  parseDec("reorder_point"),
			MaxStockLevel: parseDec("max_stock_level"),
			SafetyStock:   parseDec("safety_stock"),
			LeadTimeDays:  leadTime,
			TrackBatch:    parseBool("track_batch"),
			TrackExpiry:   parseBool("track_expiry"),
		}
		if _, err := s.CreateProduct(ctx, auth, req); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("row %d (%s): %v", rowNum, req.SKU, err))
			continue
		}
		res.Imported++
	}
	return res, nil
}

func (s *CatalogService) ExportProductsCSV(ctx context.Context, auth *domain.AuthContext) ([]byte, error) {
	page, err := s.ListProducts(ctx, auth, ProductFilter{
		OrganizationID: auth.OrganizationID,
		Pagination:     domain.PaginationParams{Page: 1, PageSize: 200},
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"sku", "barcode", "name", "category", "brand", "unit_code", "purchase_price", "selling_price", "tax_rate", "min_stock_level", "reorder_point", "max_stock_level", "safety_stock", "lead_time_days", "track_batch", "track_expiry", "total_on_hand", "total_available", "stock_value", "is_active"})
	for _, p := range page.Items {
		_ = w.Write([]string{
			p.SKU, p.Barcode, p.Name, p.CategoryName, p.Brand, p.BaseUnitCode,
			p.PurchasePrice.StringFixed(2), p.SellingPrice.StringFixed(2), p.TaxRate.StringFixed(2),
			p.MinStockLevel.StringFixed(2), p.ReorderPoint.StringFixed(2), p.MaxStockLevel.StringFixed(2),
			p.SafetyStock.StringFixed(2), strconv.Itoa(p.LeadTimeDays),
			strconv.FormatBool(p.TrackBatch), strconv.FormatBool(p.TrackExpiry),
			p.TotalOnHand.StringFixed(2), p.TotalAvailable.StringFixed(2), p.StockValue.StringFixed(2),
			strconv.FormatBool(p.IsActive),
		})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func validateProductRequest(req *ProductRequest) error {
	if req.PurchasePrice.IsNegative() || req.SellingPrice.IsNegative() || req.TaxRate.IsNegative() ||
		req.MinStockLevel.IsNegative() || req.ReorderPoint.IsNegative() || req.MaxStockLevel.IsNegative() || req.SafetyStock.IsNegative() {
		return domain.NewValidationError("prices, tax rate, and stock thresholds must be non-negative")
	}
	if req.MaxStockLevel.IsPositive() && req.ReorderPoint.GreaterThan(req.MaxStockLevel) {
		return domain.NewValidationError("reorder_point cannot exceed max_stock_level")
	}
	if req.TrackExpiry {
		req.TrackBatch = true
	}
	return nil
}
