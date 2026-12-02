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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type AdjustmentCountService struct {
	pool   *pgxpool.Pool
	engine *InventoryEngine
}

func NewAdjustmentCountService(pool *pgxpool.Pool, engine *InventoryEngine) *AdjustmentCountService {
	return &AdjustmentCountService{pool: pool, engine: engine}
}

type CreateAdjustmentRequest struct {
	BranchID          uuid.UUID       `json:"branch_id" validate:"required"`
	WarehouseID       uuid.UUID       `json:"warehouse_id" validate:"required"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id" validate:"required"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	AdjustmentType    string          `json:"adjustment_type" validate:"required,oneof=INCREASE DECREASE DAMAGE LOSS EXPIRY_WRITE_OFF REVERSAL"`
	Reason            string          `json:"reason" validate:"required,min=3"`
	Quantity          decimal.Decimal `json:"quantity" validate:"required"`
	UnitCost          decimal.Decimal `json:"unit_cost"`
	SubmitImmediately bool            `json:"submit_immediately"`
}

func (s *AdjustmentCountService) ListAdjustments(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, status string, p domain.PaginationParams) (domain.PageResult[domain.StockAdjustment], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.StockAdjustment]{}, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"sa.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("sa.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("sa.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("sa.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	if p.Search != "" {
		where = append(where, fmt.Sprintf("(sa.adjustment_number ILIKE $%d OR p.name ILIKE $%d OR p.sku ILIKE $%d OR sa.reason ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+p.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM stock_adjustments sa JOIN products p ON p.id = sa.product_id WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.StockAdjustment]{}, err
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT sa.id, sa.organization_id, sa.adjustment_number, sa.branch_id, br.name,
			sa.warehouse_id, w.name, sa.storage_location_id, sa.product_id, p.sku, p.name,
			sa.batch_id, COALESCE(b.batch_number,''), sa.adjustment_type, sa.reason,
			sa.quantity, sa.unit_cost, sa.total_cost, sa.requires_approval, sa.status,
			sa.rejection_reason, sa.created_by, COALESCE(cu.full_name,''),
			sa.approved_by, sa.approved_at, sa.posted_by, sa.posted_at, sa.created_at, sa.updated_at
		FROM stock_adjustments sa
		JOIN branches br ON br.id = sa.branch_id
		JOIN warehouses w ON w.id = sa.warehouse_id
		JOIN products p ON p.id = sa.product_id
		LEFT JOIN inventory_batches b ON b.id = sa.batch_id
		LEFT JOIN users cu ON cu.id = sa.created_by
		WHERE %s
		ORDER BY sa.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.StockAdjustment]{}, err
	}
	defer rows.Close()

	var list []domain.StockAdjustment
	for rows.Next() {
		var a domain.StockAdjustment
		if err := rows.Scan(
			&a.ID, &a.OrganizationID, &a.AdjustmentNumber, &a.BranchID, &a.BranchName,
			&a.WarehouseID, &a.WarehouseName, &a.StorageLocationID, &a.ProductID, &a.ProductSKU, &a.ProductName,
			&a.BatchID, &a.BatchNumber, &a.AdjustmentType, &a.Reason,
			&a.Quantity, &a.UnitCost, &a.TotalCost, &a.RequiresApproval, &a.Status,
			&a.RejectionReason, &a.CreatedBy, &a.CreatedByName,
			&a.ApprovedBy, &a.ApprovedAt, &a.PostedBy, &a.PostedAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.StockAdjustment]{}, err
		}
		list = append(list, a)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (s *AdjustmentCountService) GetAdjustment(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.StockAdjustment, error) {
	var a domain.StockAdjustment
	err := s.pool.QueryRow(ctx, `
		SELECT sa.id, sa.organization_id, sa.adjustment_number, sa.branch_id, br.name,
			sa.warehouse_id, w.name, sa.storage_location_id, sa.product_id, p.sku, p.name,
			sa.batch_id, COALESCE(b.batch_number,''), sa.adjustment_type, sa.reason,
			sa.quantity, sa.unit_cost, sa.total_cost, sa.requires_approval, sa.status,
			sa.rejection_reason, sa.created_by, COALESCE(cu.full_name,''),
			sa.approved_by, sa.approved_at, sa.posted_by, sa.posted_at, sa.created_at, sa.updated_at
		FROM stock_adjustments sa
		JOIN branches br ON br.id = sa.branch_id
		JOIN warehouses w ON w.id = sa.warehouse_id
		JOIN products p ON p.id = sa.product_id
		LEFT JOIN inventory_batches b ON b.id = sa.batch_id
		LEFT JOIN users cu ON cu.id = sa.created_by
		WHERE sa.id = $1 AND sa.organization_id = $2
	`, id, auth.OrganizationID).Scan(
		&a.ID, &a.OrganizationID, &a.AdjustmentNumber, &a.BranchID, &a.BranchName,
		&a.WarehouseID, &a.WarehouseName, &a.StorageLocationID, &a.ProductID, &a.ProductSKU, &a.ProductName,
		&a.BatchID, &a.BatchNumber, &a.AdjustmentType, &a.Reason,
		&a.Quantity, &a.UnitCost, &a.TotalCost, &a.RequiresApproval, &a.Status,
		&a.RejectionReason, &a.CreatedBy, &a.CreatedByName,
		&a.ApprovedBy, &a.ApprovedAt, &a.PostedBy, &a.PostedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("stock adjustment")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(a.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	return &a, nil
}

func (s *AdjustmentCountService) CreateAdjustment(ctx context.Context, auth *domain.AuthContext, req CreateAdjustmentRequest) (*domain.StockAdjustment, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	if req.Quantity.LessThanOrEqual(decimal.Zero) {
		return nil, domain.NewValidationError("adjustment quantity must be greater than zero")
	}

	var adjID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var whBranch uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2`, req.WarehouseID, auth.OrganizationID).Scan(&whBranch); err != nil || whBranch != req.BranchID {
			return domain.NewValidationError("invalid warehouse for selected branch")
		}
		var purchasePrice decimal.Decimal
		var trackBatch bool
		if err := tx.QueryRow(ctx, `SELECT purchase_price, track_batch FROM products WHERE id = $1 AND organization_id = $2`, req.ProductID, auth.OrganizationID).Scan(&purchasePrice, &trackBatch); err != nil {
			return domain.NewNotFoundError("product")
		}
		if trackBatch && req.BatchID == nil {
			return domain.NewValidationError("batch_id is required when adjusting batch-tracked inventory")
		}

		unitCost := req.UnitCost
		if unitCost.IsZero() {
			unitCost = purchasePrice
		}
		totalCost := req.Quantity.Mul(unitCost).Round(4)

		var settingsRaw json.RawMessage
		_ = tx.QueryRow(ctx, `SELECT settings FROM organizations WHERE id = $1`, auth.OrganizationID).Scan(&settingsRaw)
		var orgSettings struct {
			AdjustmentApprovalThreshold float64 `json:"adjustment_approval_threshold"`
		}
		_ = json.Unmarshal(settingsRaw, &orgSettings)
		threshold := decimal.NewFromFloat(orgSettings.AdjustmentApprovalThreshold)
		if threshold.IsZero() {
			threshold = decimal.NewFromInt(500)
		}
		requiresApproval := totalCost.GreaterThanOrEqual(threshold) || !auth.HasPermission(domain.PermInventoryApproveAdj)

		adjNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "ADJ", 4)
		if err != nil {
			return err
		}
		status := "DRAFT"
		if req.SubmitImmediately {
			status = "SUBMITTED"
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO stock_adjustments (
				organization_id, adjustment_number, branch_id, warehouse_id, storage_location_id,
				product_id, batch_id, adjustment_type, reason, quantity, unit_cost, total_cost,
				requires_approval, status, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
			RETURNING id
		`, auth.OrganizationID, adjNo, req.BranchID, req.WarehouseID, req.StorageLocationID,
			req.ProductID, req.BatchID, req.AdjustmentType, req.Reason, req.Quantity, unitCost, totalCost,
			requiresApproval, status, auth.UserID).Scan(&adjID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "CREATE", "STOCK_ADJUSTMENT", &adjID, adjNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetAdjustment(ctx, auth, adjID)
}

func (s *AdjustmentCountService) ApproveOrRejectAdjustment(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, approve bool, reason string) (*domain.StockAdjustment, error) {
	if !approve && strings.TrimSpace(reason) == "" {
		return nil, domain.NewValidationError("rejection reason is required")
	}
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, adjNo string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, adjustment_number, branch_id FROM stock_adjustments WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, auth.OrganizationID).Scan(&status, &adjNo, &brID); err != nil {
			return domain.NewNotFoundError("stock adjustment")
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "DRAFT" && status != "SUBMITTED" {
			return domain.NewConflictError(domain.CodeInvalidState, "adjustment is already "+status)
		}
		if approve {
			if _, err := tx.Exec(ctx, `UPDATE stock_adjustments SET status='APPROVED', approved_by=$1, approved_at=NOW() WHERE id=$2`, auth.UserID, id); err != nil {
				return err
			}
			return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "APPROVE", "STOCK_ADJUSTMENT", &id, adjNo, map[string]string{"status": status}, map[string]string{"status": "APPROVED"})
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_adjustments SET status='REJECTED', rejection_reason=$1 WHERE id=$2`, reason, id); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "REJECT", "STOCK_ADJUSTMENT", &id, adjNo, map[string]string{"status": status}, map[string]string{"status": "REJECTED", "reason": reason})
	})
	if err != nil {
		return nil, err
	}
	return s.GetAdjustment(ctx, auth, id)
}

func (s *AdjustmentCountService) PostAdjustment(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, idempotencyKey string) (*domain.StockAdjustment, error) {
	reqHash := repository.HashPayload(map[string]string{"adj_id": id.String()})
	err := db.WithTxRetry(ctx, s.pool, 3, func(tx pgx.Tx) error {
		idem, err := repository.AcquireIdempotencyTx(ctx, tx, auth.OrganizationID, "ADJUSTMENT_POST", idempotencyKey, reqHash)
		if err != nil {
			return err
		}
		if idem.Found {
			return nil
		}

		var a domain.StockAdjustment
		if err := tx.QueryRow(ctx, `
			SELECT id, organization_id, adjustment_number, branch_id, warehouse_id, storage_location_id,
				product_id, batch_id, adjustment_type, reason, quantity, unit_cost, requires_approval, status
			FROM stock_adjustments WHERE id=$1 AND organization_id=$2 FOR UPDATE
		`, id, auth.OrganizationID).Scan(
			&a.ID, &a.OrganizationID, &a.AdjustmentNumber, &a.BranchID, &a.WarehouseID, &a.StorageLocationID,
			&a.ProductID, &a.BatchID, &a.AdjustmentType, &a.Reason, &a.Quantity, &a.UnitCost, &a.RequiresApproval, &a.Status,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("stock adjustment")
			}
			return err
		}
		if !auth.CanAccessBranch(a.BranchID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if a.Status == "POSTED" {
			return domain.NewConflictError(domain.CodeInvalidState, "adjustment is already posted")
		}
		if a.RequiresApproval && a.Status != "APPROVED" {
			return domain.NewConflictError(domain.CodeInvalidState, "this adjustment requires manager approval before posting")
		}
		if !a.RequiresApproval && a.Status != "DRAFT" && a.Status != "SUBMITTED" && a.Status != "APPROVED" {
			return domain.NewConflictError(domain.CodeInvalidState, "cannot post adjustment in status "+a.Status)
		}

		key := BalanceKey{
			OrganizationID:    a.OrganizationID,
			BranchID:          a.BranchID,
			WarehouseID:       a.WarehouseID,
			StorageLocationID: a.StorageLocationID,
			ProductID:         a.ProductID,
			BatchID:           a.BatchID,
		}

		delta := a.Quantity
		txnType := "STOCK_ADJUSTMENT"
		allowBlocked := false
		if a.AdjustmentType != "INCREASE" {
			delta = a.Quantity.Neg()
		}
		if a.AdjustmentType == "EXPIRY_WRITE_OFF" || a.AdjustmentType == "REVERSAL" {
			allowBlocked = true
		}

		if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
			Key:               key,
			TransactionType:   txnType,
			BalanceBucket:     "ON_HAND",
			Delta:             delta,
			UnitCost:          a.UnitCost,
			ReferenceType:     "ADJUSTMENT",
			ReferenceID:       &a.ID,
			ReferenceNumber:   a.AdjustmentNumber,
			Reason:            fmt.Sprintf("%s: %s", a.AdjustmentType, a.Reason),
			IdempotencyKey:    idempotencyKey,
			CreatedBy:         auth.UserID,
			AllowBlockedBatch: allowBlocked,
		}); err != nil {
			return err
		}

		if a.AdjustmentType == "DAMAGE" {
			if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
				Key:               key,
				TransactionType:   "DAMAGE_RECORD",
				BalanceBucket:     "DAMAGED",
				Delta:             a.Quantity,
				UnitCost:          a.UnitCost,
				ReferenceType:     "ADJUSTMENT",
				ReferenceID:       &a.ID,
				ReferenceNumber:   a.AdjustmentNumber,
				Reason:            a.Reason,
				IdempotencyKey:    idempotencyKey,
				CreatedBy:         auth.UserID,
				AllowBlockedBatch: true,
			}); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE stock_adjustments SET status='POSTED', posted_by=$1, posted_at=NOW() WHERE id=$2`, auth.UserID, a.ID); err != nil {
			return err
		}
		if err := repository.WriteAuditFromAuth(ctx, tx, auth, &a.BranchID, "POST", "STOCK_ADJUSTMENT", &a.ID, a.AdjustmentNumber, map[string]string{"status": a.Status}, map[string]string{"status": "POSTED"}); err != nil {
			return err
		}
		return repository.SaveIdempotencyTx(ctx, tx, auth.OrganizationID, "ADJUSTMENT_POST", idempotencyKey, reqHash, 200, map[string]any{"id": a.ID, "status": "POSTED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetAdjustment(ctx, auth, id)
}

// Physical Stock Counts

type CreateCountSessionRequest struct {
	BranchID    uuid.UUID   `json:"branch_id" validate:"required"`
	WarehouseID uuid.UUID   `json:"warehouse_id" validate:"required"`
	CountType   string      `json:"count_type" validate:"required,oneof=FULL CYCLE SPOT"`
	CategoryID  *uuid.UUID  `json:"category_id"`
	ProductIDs  []uuid.UUID `json:"product_ids"`
	Notes       string      `json:"notes"`
}

type RecordCountItemsRequest struct {
	Items []struct {
		CountItemID uuid.UUID       `json:"count_item_id" validate:"required"`
		CountedQty  decimal.Decimal `json:"counted_qty"`
		Notes       string          `json:"notes"`
	} `json:"items" validate:"required,min=1"`
}

func (s *AdjustmentCountService) ListCountSessions(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, p domain.PaginationParams) (domain.PageResult[domain.InventoryCountSession], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.InventoryCountSession]{}, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"cs.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("cs.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("cs.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM inventory_count_sessions cs WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.InventoryCountSession]{}, err
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT cs.id, cs.organization_id, cs.count_number, cs.branch_id, br.name, cs.warehouse_id, w.name,
			cs.count_type, cs.status, cs.notes, cs.initiated_at, cs.submitted_at, cs.posted_at,
			cs.created_by, COALESCE(cu.full_name,''), cs.created_at, cs.updated_at
		FROM inventory_count_sessions cs
		JOIN branches br ON br.id = cs.branch_id
		JOIN warehouses w ON w.id = cs.warehouse_id
		LEFT JOIN users cu ON cu.id = cs.created_by
		WHERE %s
		ORDER BY cs.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.InventoryCountSession]{}, err
	}
	defer rows.Close()
	var list []domain.InventoryCountSession
	for rows.Next() {
		var c domain.InventoryCountSession
		if err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.CountNumber, &c.BranchID, &c.BranchName, &c.WarehouseID, &c.WarehouseName,
			&c.CountType, &c.Status, &c.Notes, &c.InitiatedAt, &c.SubmittedAt, &c.PostedAt,
			&c.CreatedBy, &c.CreatedByName, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.InventoryCountSession]{}, err
		}
		list = append(list, c)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

func (s *AdjustmentCountService) GetCountSession(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.InventoryCountSession, error) {
	var c domain.InventoryCountSession
	err := s.pool.QueryRow(ctx, `
		SELECT cs.id, cs.organization_id, cs.count_number, cs.branch_id, br.name, cs.warehouse_id, w.name,
			cs.count_type, cs.status, cs.notes, cs.initiated_at, cs.submitted_at, cs.posted_at,
			cs.created_by, COALESCE(cu.full_name,''), cs.created_at, cs.updated_at
		FROM inventory_count_sessions cs
		JOIN branches br ON br.id = cs.branch_id
		JOIN warehouses w ON w.id = cs.warehouse_id
		LEFT JOIN users cu ON cu.id = cs.created_by
		WHERE cs.id = $1 AND cs.organization_id = $2
	`, id, auth.OrganizationID).Scan(
		&c.ID, &c.OrganizationID, &c.CountNumber, &c.BranchID, &c.BranchName, &c.WarehouseID, &c.WarehouseName,
		&c.CountType, &c.Status, &c.Notes, &c.InitiatedAt, &c.SubmittedAt, &c.PostedAt,
		&c.CreatedBy, &c.CreatedByName, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("inventory count session")
		}
		return nil, err
	}
	if !auth.CanAccessBranch(c.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	rows, err := s.pool.Query(ctx, `
		SELECT ci.id, ci.session_id, ci.product_id, p.sku, p.name, ci.batch_id, COALESCE(b.batch_number,''),
			ci.storage_location_id, ci.system_qty_at_start,
			COALESCE(ib.on_hand_qty, 0) AS current_system_qty,
			ci.counted_qty, ci.system_qty_at_post, ci.variance_qty, ci.unit_cost, ci.notes, ci.counted_at
		FROM inventory_count_items ci
		JOIN products p ON p.id = ci.product_id
		LEFT JOIN inventory_batches b ON b.id = ci.batch_id
		LEFT JOIN inventory_balances ib
			ON ib.organization_id = $2 AND ib.branch_id = $3 AND ib.warehouse_id = $4
			AND ib.storage_location_id IS NOT DISTINCT FROM ci.storage_location_id
			AND ib.product_id = ci.product_id
			AND ib.batch_id IS NOT DISTINCT FROM ci.batch_id
		WHERE ci.session_id = $1
		ORDER BY p.sku ASC, b.batch_number ASC NULLS FIRST
	`, c.ID, c.OrganizationID, c.BranchID, c.WarehouseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c.Items = []domain.InventoryCountItem{}
	for rows.Next() {
		var it domain.InventoryCountItem
		if err := rows.Scan(
			&it.ID, &it.SessionID, &it.ProductID, &it.ProductSKU, &it.ProductName, &it.BatchID, &it.BatchNumber,
			&it.StorageLocationID, &it.SystemQtyAtStart, &it.CurrentSystemQty,
			&it.CountedQty, &it.SystemQtyAtPost, &it.VarianceQty, &it.UnitCost, &it.Notes, &it.CountedAt,
		); err != nil {
			return nil, err
		}
		c.Items = append(c.Items, it)
	}
	return &c, rows.Err()
}

func (s *AdjustmentCountService) CreateCountSession(ctx context.Context, auth *domain.AuthContext, req CreateCountSessionRequest) (*domain.InventoryCountSession, error) {
	if !auth.CanAccessBranch(req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	var sessionID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var whBranch uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT branch_id FROM warehouses WHERE id = $1 AND organization_id = $2`, req.WarehouseID, auth.OrganizationID).Scan(&whBranch); err != nil || whBranch != req.BranchID {
			return domain.NewValidationError("invalid warehouse for branch")
		}

		cntNo, err := db.NextDocumentNumber(ctx, tx, auth.OrganizationID, "CNT", 4)
		if err != nil {
			return err
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO inventory_count_sessions (organization_id, count_number, branch_id, warehouse_id, count_type, status, notes, created_by)
			VALUES ($1,$2,$3,$4,$5,'OPEN',$6,$7)
			RETURNING id
		`, auth.OrganizationID, cntNo, req.BranchID, req.WarehouseID, req.CountType, req.Notes, auth.UserID).Scan(&sessionID); err != nil {
			return err
		}

		// Snapshot current balances in warehouse (or selected products/category)
		where := []string{"ib.organization_id = $1", "ib.branch_id = $2", "ib.warehouse_id = $3", "ib.on_hand_qty > 0"}
		args := []any{auth.OrganizationID, req.BranchID, req.WarehouseID}
		idx := 4
		if req.CategoryID != nil {
			where = append(where, fmt.Sprintf("(p.category_id = $%d OR p.subcategory_id = $%d)", idx, idx))
			args = append(args, *req.CategoryID)
			idx++
		}
		if len(req.ProductIDs) > 0 {
			where = append(where, fmt.Sprintf("ib.product_id = ANY($%d)", idx))
			args = append(args, req.ProductIDs)
			idx++
		}

		q := fmt.Sprintf(`
			INSERT INTO inventory_count_items (session_id, product_id, batch_id, storage_location_id, system_qty_at_start, unit_cost)
			SELECT $%d, ib.product_id, ib.batch_id, ib.storage_location_id, ib.on_hand_qty,
				CASE WHEN ib.avg_unit_cost > 0 THEN ib.avg_unit_cost ELSE p.purchase_price END
			FROM inventory_balances ib
			JOIN products p ON p.id = ib.product_id
			WHERE %s
		`, idx, strings.Join(where, " AND "))
		args = append(args, sessionID)
		tag, err := tx.Exec(ctx, q, args...)
		if err != nil {
			return err
		}

		// If spot count for explicit product IDs that had zero balance, ensure count lines still exist
		if tag.RowsAffected() == 0 && len(req.ProductIDs) > 0 {
			for _, pid := range req.ProductIDs {
				var cost decimal.Decimal
				_ = tx.QueryRow(ctx, `SELECT purchase_price FROM products WHERE id=$1 AND organization_id=$2`, pid, auth.OrganizationID).Scan(&cost)
				_, _ = tx.Exec(ctx, `
					INSERT INTO inventory_count_items (session_id, product_id, system_qty_at_start, unit_cost)
					VALUES ($1, $2, 0, $3)
				`, sessionID, pid, cost)
			}
		}

		return repository.WriteAuditFromAuth(ctx, tx, auth, &req.BranchID, "CREATE", "STOCK_COUNT", &sessionID, cntNo, nil, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetCountSession(ctx, auth, sessionID)
}

func (s *AdjustmentCountService) RecordCounts(ctx context.Context, auth *domain.AuthContext, id uuid.UUID, req RecordCountItemsRequest) (*domain.InventoryCountSession, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, branch_id FROM inventory_count_sessions WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, auth.OrganizationID).Scan(&status, &brID); err != nil {
			return domain.NewNotFoundError("inventory count session")
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "OPEN" && status != "COUNTING" {
			return domain.NewConflictError(domain.CodeInvalidState, "counts can only be recorded on OPEN or COUNTING sessions")
		}
		for _, it := range req.Items {
			if it.CountedQty.IsNegative() {
				return domain.NewValidationError("counted_qty cannot be negative")
			}
			if _, err := tx.Exec(ctx, `
				UPDATE inventory_count_items
				SET counted_qty = $1, notes = $2, counted_by = $3, counted_at = NOW()
				WHERE id = $4 AND session_id = $5
			`, it.CountedQty, it.Notes, auth.UserID, it.CountItemID, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE inventory_count_sessions SET status = 'COUNTING' WHERE id = $1 AND status = 'OPEN'`, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetCountSession(ctx, auth, id)
}

func (s *AdjustmentCountService) SubmitCountSession(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.InventoryCountSession, error) {
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, cntNo string
		var brID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT status, count_number, branch_id FROM inventory_count_sessions WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, auth.OrganizationID).Scan(&status, &cntNo, &brID); err != nil {
			return domain.NewNotFoundError("inventory count session")
		}
		if !auth.CanAccessBranch(brID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if status != "OPEN" && status != "COUNTING" {
			return domain.NewConflictError(domain.CodeInvalidState, "count session cannot be submitted in status "+status)
		}
		var uncounted int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM inventory_count_items WHERE session_id = $1 AND counted_qty IS NULL`, id).Scan(&uncounted)
		if uncounted > 0 {
			return domain.NewValidationError(fmt.Sprintf("%d items have not been counted yet", uncounted))
		}
		if _, err := tx.Exec(ctx, `UPDATE inventory_count_sessions SET status='SUBMITTED', submitted_by=$1, submitted_at=NOW() WHERE id=$2`, auth.UserID, id); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &brID, "SUBMIT", "STOCK_COUNT", &id, cntNo, map[string]string{"status": status}, map[string]string{"status": "SUBMITTED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetCountSession(ctx, auth, id)
}

// PostCountSession computes variance against locked live on-hand inventory and records COUNT_ADJUSTMENT ledger entries.
func (s *AdjustmentCountService) PostCountSession(ctx context.Context, auth *domain.AuthContext, id uuid.UUID) (*domain.InventoryCountSession, error) {
	err := db.WithTxRetry(ctx, s.pool, 3, func(tx pgx.Tx) error {
		var cs domain.InventoryCountSession
		if err := tx.QueryRow(ctx, `
			SELECT id, organization_id, count_number, branch_id, warehouse_id, status
			FROM inventory_count_sessions WHERE id=$1 AND organization_id=$2 FOR UPDATE
		`, id, auth.OrganizationID).Scan(&cs.ID, &cs.OrganizationID, &cs.CountNumber, &cs.BranchID, &cs.WarehouseID, &cs.Status); err != nil {
			return domain.NewNotFoundError("inventory count session")
		}
		if !auth.CanAccessBranch(cs.BranchID) {
			return domain.NewForbiddenError("you do not have access to this branch")
		}
		if cs.Status != "SUBMITTED" {
			return domain.NewConflictError(domain.CodeInvalidState, "only SUBMITTED count sessions can be posted")
		}

		rows, err := tx.Query(ctx, `
			SELECT ci.id, ci.product_id, p.sku, ci.batch_id, ci.storage_location_id, ci.counted_qty, ci.unit_cost
			FROM inventory_count_items ci
			JOIN products p ON p.id = ci.product_id
			WHERE ci.session_id = $1
			ORDER BY ci.product_id ASC, ci.batch_id ASC NULLS FIRST, ci.id ASC
			FOR UPDATE OF ci
		`, cs.ID)
		if err != nil {
			return err
		}
		type cntWork struct {
			id      uuid.UUID
			prodID  uuid.UUID
			sku     string
			batchID *uuid.UUID
			locID   *uuid.UUID
			counted decimal.Decimal
			cost    decimal.Decimal
		}
		var list []cntWork
		for rows.Next() {
			var w cntWork
			if err := rows.Scan(&w.id, &w.prodID, &w.sku, &w.batchID, &w.locID, &w.counted, &w.cost); err != nil {
				rows.Close()
				return err
			}
			list = append(list, w)
		}
		rows.Close()

		for _, w := range list {
			key := BalanceKey{
				OrganizationID:    cs.OrganizationID,
				BranchID:          cs.BranchID,
				WarehouseID:       cs.WarehouseID,
				StorageLocationID: w.locID,
				ProductID:         w.prodID,
				BatchID:           w.batchID,
			}
			bal, err := s.engine.EnsureAndLockBalanceTx(ctx, tx, key)
			if err != nil {
				return err
			}
			variance := w.counted.Sub(bal.OnHandQty)
			if _, err := tx.Exec(ctx, `
				UPDATE inventory_count_items SET system_qty_at_post = $1, variance_qty = $2 WHERE id = $3
			`, bal.OnHandQty, variance, w.id); err != nil {
				return err
			}

			if !variance.IsZero() {
				if _, err := s.engine.ApplyLedgerMutationTx(ctx, tx, LedgerMutation{
					Key:               key,
					SKU:               w.sku,
					TransactionType:   "COUNT_ADJUSTMENT",
					BalanceBucket:     "ON_HAND",
					Delta:             variance,
					UnitCost:          w.cost,
					ReferenceType:     "COUNT_SESSION",
					ReferenceID:       &cs.ID,
					ReferenceNumber:   cs.CountNumber,
					Reason:            fmt.Sprintf("Physical count variance adjustment (system=%s, counted=%s)", bal.OnHandQty.StringFixed(2), w.counted.StringFixed(2)),
					CreatedBy:         auth.UserID,
					AllowBlockedBatch: true,
				}); err != nil {
					return err
				}
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE inventory_count_sessions SET status='POSTED', posted_by=$1, posted_at=NOW() WHERE id=$2`, auth.UserID, cs.ID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, &cs.BranchID, "POST", "STOCK_COUNT", &cs.ID, cs.CountNumber, map[string]string{"status": "SUBMITTED"}, map[string]string{"status": "POSTED"})
	})
	if err != nil {
		return nil, err
	}
	return s.GetCountSession(ctx, auth, id)
}
