package service

import (
	"context"
	"encoding/json"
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

type OrgService struct {
	pool *pgxpool.Pool
}

func NewOrgService(pool *pgxpool.Pool) *OrgService {
	return &OrgService{pool: pool}
}

type UpdateOrganizationRequest struct {
	Name         string          `json:"name" validate:"required,min=2,max=200"`
	LegalName    string          `json:"legal_name"`
	TaxID        string          `json:"tax_id"`
	BaseCurrency string          `json:"base_currency" validate:"required,len=3"`
	Timezone     string          `json:"timezone" validate:"required"`
	Email        string          `json:"email"`
	Phone        string          `json:"phone"`
	Address      string          `json:"address"`
	Settings     json.RawMessage `json:"settings"`
}

func (s *OrgService) GetOrganization(ctx context.Context, orgID uuid.UUID) (*domain.Organization, error) {
	var o domain.Organization
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, legal_name, tax_id, base_currency, timezone, email, phone, address, settings, created_at, updated_at
		FROM organizations WHERE id = $1
	`, orgID).Scan(&o.ID, &o.Name, &o.LegalName, &o.TaxID, &o.BaseCurrency, &o.Timezone, &o.Email, &o.Phone, &o.Address, &o.Settings, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("organization")
		}
		return nil, err
	}
	return &o, nil
}

func (s *OrgService) UpdateOrganization(ctx context.Context, auth *domain.AuthContext, req UpdateOrganizationRequest) (*domain.Organization, error) {
	existing, err := s.GetOrganization(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	settings := existing.Settings
	if len(req.Settings) > 0 {
		settings = req.Settings
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE organizations
			SET name=$1, legal_name=$2, tax_id=$3, base_currency=$4, timezone=$5, email=$6, phone=$7, address=$8, settings=$9
			WHERE id=$10
		`, req.Name, req.LegalName, req.TaxID, strings.ToUpper(req.BaseCurrency), req.Timezone, req.Email, req.Phone, req.Address, settings, auth.OrganizationID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPDATE", "ORGANIZATION", &auth.OrganizationID, req.Name, existing, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetOrganization(ctx, auth.OrganizationID)
}

// Branches

type BranchRequest struct {
	Code               string          `json:"code" validate:"required,min=2,max=40"`
	Name               string          `json:"name" validate:"required,min=2,max=200"`
	Address            string          `json:"address"`
	City               string          `json:"city"`
	State              string          `json:"state"`
	Country            string          `json:"country"`
	PostalCode         string          `json:"postal_code"`
	Phone              string          `json:"phone"`
	Email              string          `json:"email"`
	ManagerName        string          `json:"manager_name"`
	DefaultWarehouseID *uuid.UUID      `json:"default_warehouse_id"`
	Settings           json.RawMessage `json:"settings"`
	IsActive           *bool           `json:"is_active"`
}

func (s *OrgService) ListBranches(ctx context.Context, auth *domain.AuthContext, includeInactive bool) ([]domain.Branch, error) {
	where := []string{"organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if !includeInactive {
		where = append(where, "is_active = TRUE")
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, organization_id, code, name, address, city, state, country, postal_code,
			phone, email, manager_name, default_warehouse_id, settings, is_active, created_at, updated_at
		FROM branches
		WHERE %s
		ORDER BY name ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	branches := []domain.Branch{}
	for rows.Next() {
		var b domain.Branch
		if err := rows.Scan(&b.ID, &b.OrganizationID, &b.Code, &b.Name, &b.Address, &b.City, &b.State, &b.Country, &b.PostalCode,
			&b.Phone, &b.Email, &b.ManagerName, &b.DefaultWarehouseID, &b.Settings, &b.IsActive, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		branches = append(branches, b)
	}
	return branches, rows.Err()
}

func (s *OrgService) GetBranchOverview(ctx context.Context, auth *domain.AuthContext, branchID uuid.UUID) (*domain.BranchOverview, error) {
	if !auth.CanAccessBranch(branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	var b domain.Branch
	err := s.pool.QueryRow(ctx, `
		SELECT id, organization_id, code, name, address, city, state, country, postal_code,
			phone, email, manager_name, default_warehouse_id, settings, is_active, created_at, updated_at
		FROM branches WHERE id = $1 AND organization_id = $2
	`, branchID, auth.OrganizationID).Scan(&b.ID, &b.OrganizationID, &b.Code, &b.Name, &b.Address, &b.City, &b.State, &b.Country, &b.PostalCode,
		&b.Phone, &b.Email, &b.ManagerName, &b.DefaultWarehouseID, &b.Settings, &b.IsActive, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("branch")
		}
		return nil, err
	}

	ov := &domain.BranchOverview{Branch: b}
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM warehouses WHERE branch_id = $1 AND is_active = TRUE`, branchID).Scan(&ov.WarehouseCount)

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT ib.product_id) FILTER (WHERE ib.on_hand_qty > 0),
			COALESCE(SUM(ib.on_hand_qty), 0),
			COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0),
			COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0),
			COALESCE(SUM(ib.incoming_qty), 0),
			COALESCE(SUM(ib.in_transit_qty), 0)
		FROM inventory_balances ib
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE ib.branch_id = $1
	`, branchID).Scan(&ov.SKUCount, &ov.TotalOnHandUnits, &ov.TotalAvailable, &ov.StockValue, &ov.IncomingUnits, &ov.InTransitInUnits)

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM stock_transfers
		WHERE source_branch_id = $1 AND status IN ('SUBMITTED', 'APPROVED', 'DISPATCHED', 'PARTIALLY_RECEIVED')
	`, branchID).Scan(&ov.OutgoingTransfers)

	_ = s.pool.QueryRow(ctx, `
		WITH branch_stock AS (
			SELECT p.id, p.reorder_point,
				COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0) AS avail
			FROM products p
			LEFT JOIN inventory_balances ib ON ib.product_id = p.id AND ib.branch_id = $1
			LEFT JOIN inventory_batches b ON b.id = ib.batch_id
			WHERE p.organization_id = $2 AND p.is_active = TRUE AND p.reorder_point > 0
			GROUP BY p.id, p.reorder_point
		)
		SELECT COUNT(*) FROM branch_stock WHERE avail <= reorder_point
	`, branchID, auth.OrganizationID).Scan(&ov.LowStockProducts)

	return ov, nil
}

func (s *OrgService) CreateBranch(ctx context.Context, auth *domain.AuthContext, req BranchRequest) (*domain.Branch, error) {
	settings := json.RawMessage(`{"near_expiry_days": 30, "auto_allocate_fefo": true}`)
	if len(req.Settings) > 0 {
		settings = req.Settings
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var branchID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO branches (organization_id, code, name, address, city, state, country, postal_code, phone, email, manager_name, settings, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING id
		`, auth.OrganizationID, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.Address, req.City, req.State, req.Country, req.PostalCode, req.Phone, req.Email, req.ManagerName, settings, isActive).Scan(&branchID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "branch code already exists")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &branchID, "CREATE", "BRANCH", &branchID, req.Code, nil, req)
	})
	if err != nil {
		return nil, err
	}
	ov, err := s.GetBranchOverview(ctx, auth, branchID)
	if err != nil {
		return nil, err
	}
	return &ov.Branch, nil
}

func (s *OrgService) UpdateBranch(ctx context.Context, auth *domain.AuthContext, branchID uuid.UUID, req BranchRequest) (*domain.Branch, error) {
	if !auth.CanAccessBranch(branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	ov, err := s.GetBranchOverview(ctx, auth, branchID)
	if err != nil {
		return nil, err
	}
	settings := ov.Branch.Settings
	if len(req.Settings) > 0 {
		settings = req.Settings
	}
	isActive := ov.Branch.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE branches
			SET code=$1, name=$2, address=$3, city=$4, state=$5, country=$6, postal_code=$7,
				phone=$8, email=$9, manager_name=$10, default_warehouse_id=$11, settings=$12, is_active=$13
			WHERE id=$14 AND organization_id=$15
		`, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.Address, req.City, req.State, req.Country, req.PostalCode,
			req.Phone, req.Email, req.ManagerName, req.DefaultWarehouseID, settings, isActive, branchID, auth.OrganizationID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &branchID, "UPDATE", "BRANCH", &branchID, req.Code, ov.Branch, req)
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.GetBranchOverview(ctx, auth, branchID)
	if err != nil {
		return nil, err
	}
	return &updated.Branch, nil
}

// Warehouses

type WarehouseRequest struct {
	BranchID      uuid.UUID `json:"branch_id" validate:"required"`
	Code          string    `json:"code" validate:"required,min=2,max=40"`
	Name          string    `json:"name" validate:"required,min=2,max=200"`
	WarehouseType string    `json:"warehouse_type" validate:"required,oneof=MAIN COLD_STORAGE QUARANTINE RETAIL GENERAL"`
	Address       string    `json:"address"`
	IsDefault     bool      `json:"is_default"`
	IsActive      *bool     `json:"is_active"`
}

func (s *OrgService) ListWarehouses(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID) ([]domain.Warehouse, error) {
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"w.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("w.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("w.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT w.id, w.organization_id, w.branch_id, b.name, w.code, w.name, w.warehouse_type,
			w.address, w.is_default, w.is_active, w.created_at, w.updated_at
		FROM warehouses w
		JOIN branches b ON b.id = w.branch_id
		WHERE %s
		ORDER BY b.name ASC, w.is_default DESC, w.name ASC
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Warehouse{}
	for rows.Next() {
		var w domain.Warehouse
		if err := rows.Scan(&w.ID, &w.OrganizationID, &w.BranchID, &w.BranchName, &w.Code, &w.Name,
			&w.WarehouseType, &w.Address, &w.IsDefault, &w.IsActive, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *OrgService) CreateWarehouse(ctx context.Context, auth *domain.AuthContext, req WarehouseRequest) (*domain.Warehouse, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var whID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if req.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE warehouses SET is_default = FALSE WHERE branch_id = $1`, req.BranchID); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO warehouses (organization_id, branch_id, code, name, warehouse_type, address, is_default, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, auth.OrganizationID, req.BranchID, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.WarehouseType, req.Address, req.IsDefault, isActive).Scan(&whID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "warehouse code already exists")
			}
			return err
		}
		if req.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE branches SET default_warehouse_id = $1 WHERE id = $2`, whID, req.BranchID); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "CREATE", "WAREHOUSE", &whID, req.Code, nil, req)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.ListWarehouses(ctx, auth, &req.BranchID)
	if err != nil {
		return nil, err
	}
	for _, w := range list {
		if w.ID == whID {
			return &w, nil
		}
	}
	return nil, domain.NewNotFoundError("warehouse")
}

func (s *OrgService) UpdateWarehouse(ctx context.Context, auth *domain.AuthContext, whID uuid.UUID, req WarehouseRequest) (*domain.Warehouse, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	var oldBranchID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2`, whID, auth.OrganizationID).Scan(&oldBranchID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("warehouse")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(oldBranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this warehouse's branch")
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if req.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE warehouses SET is_default = FALSE WHERE branch_id = $1`, req.BranchID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE warehouses SET code=$1, name=$2, warehouse_type=$3, address=$4, is_default=$5, is_active=$6
			WHERE id=$7 AND organization_id=$8
		`, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.WarehouseType, req.Address, req.IsDefault, isActive, whID, auth.OrganizationID); err != nil {
			return err
		}
		if req.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE branches SET default_warehouse_id = $1 WHERE id = $2`, whID, req.BranchID); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "UPDATE", "WAREHOUSE", &whID, req.Code, nil, req)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.ListWarehouses(ctx, auth, &req.BranchID)
	if err != nil {
		return nil, err
	}
	for _, w := range list {
		if w.ID == whID {
			return &w, nil
		}
	}
	return nil, domain.NewNotFoundError("warehouse")
}

// Storage Locations

type StorageLocationRequest struct {
	WarehouseID  uuid.UUID `json:"warehouse_id" validate:"required"`
	Code         string    `json:"code" validate:"required,min=1,max=50"`
	Name         string    `json:"name" validate:"required,min=1,max=150"`
	Aisle        string    `json:"aisle"`
	Rack         string    `json:"rack"`
	Bin          string    `json:"bin"`
	LocationType string    `json:"location_type" validate:"required,oneof=STORAGE RECEIVING DISPATCH QUARANTINE DAMAGED"`
	IsActive     *bool     `json:"is_active"`
}

func (s *OrgService) ListStorageLocations(ctx context.Context, auth *domain.AuthContext, warehouseID *uuid.UUID) ([]domain.StorageLocation, error) {
	where := []string{"sl.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("sl.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if warehouseID != nil {
		where = append(where, fmt.Sprintf("sl.warehouse_id = $%d", idx))
		args = append(args, *warehouseID)
		idx++
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT sl.id, sl.organization_id, sl.branch_id, sl.warehouse_id, w.name, b.name,
			sl.code, sl.name, sl.aisle, sl.rack, sl.bin, sl.location_type, sl.is_active, sl.created_at, sl.updated_at
		FROM storage_locations sl
		JOIN warehouses w ON w.id = sl.warehouse_id
		JOIN branches b ON b.id = sl.branch_id
		WHERE %s
		ORDER BY w.name, sl.code
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.StorageLocation{}
	for rows.Next() {
		var l domain.StorageLocation
		if err := rows.Scan(&l.ID, &l.OrganizationID, &l.BranchID, &l.WarehouseID, &l.WarehouseName, &l.BranchName,
			&l.Code, &l.Name, &l.Aisle, &l.Rack, &l.Bin, &l.LocationType, &l.IsActive, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *OrgService) CreateStorageLocation(ctx context.Context, auth *domain.AuthContext, req StorageLocationRequest) (*domain.StorageLocation, error) {
	var branchID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2`, req.WarehouseID, auth.OrganizationID).Scan(&branchID); err != nil {
		return nil, domain.NewNotFoundError("warehouse")
	}
	if !auth.CanAccessBranch(branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var locID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO storage_locations (organization_id, branch_id, warehouse_id, code, name, aisle, rack, bin, location_type, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id
		`, auth.OrganizationID, branchID, req.WarehouseID, strings.ToUpper(strings.TrimSpace(req.Code)), req.Name, req.Aisle, req.Rack, req.Bin, req.LocationType, isActive).Scan(&locID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "storage location code already exists in this warehouse")
			}
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &branchID, "CREATE", "STORAGE_LOCATION", &locID, req.Code, nil, req)
	})
	if err != nil {
		return nil, err
	}
	locs, err := s.ListStorageLocations(ctx, auth, &req.WarehouseID)
	if err != nil {
		return nil, err
	}
	for _, l := range locs {
		if l.ID == locID {
			return &l, nil
		}
	}
	return nil, domain.NewNotFoundError("storage location")
}

// Keep decimal import used cleanly for future branch helpers
var _ = decimal.Zero
