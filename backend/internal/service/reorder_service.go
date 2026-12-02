package service

import (
	"context"
	"encoding/json"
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

type ReorderService struct {
	pool  *pgxpool.Pool
	poSvc *PurchaseOrderService
}

func NewReorderService(pool *pgxpool.Pool, poSvc *PurchaseOrderService) *ReorderService {
	return &ReorderService{pool: pool, poSvc: poSvc}
}

type UpsertReorderPolicyRequest struct {
	ProductID           uuid.UUID       `json:"product_id" validate:"required"`
	BranchID            *uuid.UUID      `json:"branch_id"`
	PreferredSupplierID *uuid.UUID      `json:"preferred_supplier_id"`
	PolicyType          string          `json:"policy_type" validate:"required,oneof=MIN_MAX REORDER_POINT_EOQ FIXED_QTY"`
	MinStockLevel       decimal.Decimal `json:"min_stock_level"`
	ReorderPoint        decimal.Decimal `json:"reorder_point"`
	MaxStockLevel       decimal.Decimal `json:"max_stock_level"`
	SafetyStock         decimal.Decimal `json:"safety_stock"`
	LeadTimeDays        int             `json:"lead_time_days"`
	DemandWindowDays    int             `json:"demand_window_days" validate:"min=1,max=365"`
	MinOrderQty         decimal.Decimal `json:"min_order_qty"`
	IsActive            *bool           `json:"is_active"`
}

func (s *ReorderService) ListPolicies(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID) ([]domain.ReorderPolicy, error) {
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"rp.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("(rp.branch_id IS NULL OR rp.branch_id = ANY($%d))", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("(rp.branch_id IS NULL OR rp.branch_id = $%d)", idx))
		args = append(args, *branchID)
		idx++
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT rp.id, rp.organization_id, rp.product_id, p.sku, p.name,
			rp.branch_id, COALESCE(b.name,'All Branches'), rp.preferred_supplier_id, COALESCE(sup.business_name,''),
			rp.policy_type, rp.min_stock_level, rp.reorder_point, rp.max_stock_level, rp.safety_stock,
			rp.lead_time_days, rp.demand_window_days, rp.min_order_qty, rp.is_active, rp.created_at, rp.updated_at
		FROM reorder_policies rp
		JOIN products p ON p.id = rp.product_id
		LEFT JOIN branches b ON b.id = rp.branch_id
		LEFT JOIN suppliers sup ON sup.id = rp.preferred_supplier_id
		WHERE %s
		ORDER BY p.name ASC, b.name ASC NULLS FIRST
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ReorderPolicy{}
	for rows.Next() {
		var r domain.ReorderPolicy
		if err := rows.Scan(
			&r.ID, &r.OrganizationID, &r.ProductID, &r.ProductSKU, &r.ProductName,
			&r.BranchID, &r.BranchName, &r.PreferredSupplierID, &r.SupplierName,
			&r.PolicyType, &r.MinStockLevel, &r.ReorderPoint, &r.MaxStockLevel, &r.SafetyStock,
			&r.LeadTimeDays, &r.DemandWindowDays, &r.MinOrderQty, &r.IsActive, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *ReorderService) UpsertPolicy(ctx context.Context, auth *domain.AuthContext, req UpsertReorderPolicyRequest) (*domain.ReorderPolicy, error) {
	if req.BranchID != nil && !auth.CanAccessBranch(*req.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}
	if req.MinStockLevel.IsNegative() || req.ReorderPoint.IsNegative() || req.MaxStockLevel.IsNegative() || req.SafetyStock.IsNegative() || req.LeadTimeDays < 0 {
		return nil, domain.NewValidationError("thresholds and lead time must be non-negative")
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var id uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO reorder_policies (
				organization_id, product_id, branch_id, preferred_supplier_id, policy_type,
				min_stock_level, reorder_point, max_stock_level, safety_stock, lead_time_days,
				demand_window_days, min_order_qty, is_active
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (organization_id, product_id, branch_id)
			DO UPDATE SET preferred_supplier_id=$4, policy_type=$5, min_stock_level=$6, reorder_point=$7,
				max_stock_level=$8, safety_stock=$9, lead_time_days=$10, demand_window_days=$11, min_order_qty=$12, is_active=$13
			RETURNING id
		`, auth.OrganizationID, req.ProductID, req.BranchID, req.PreferredSupplierID, req.PolicyType,
			req.MinStockLevel, req.ReorderPoint, req.MaxStockLevel, req.SafetyStock, req.LeadTimeDays,
			req.DemandWindowDays, req.MinOrderQty, isActive).Scan(&id)
		if err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, req.BranchID, "UPSERT_POLICY", "REORDER_POLICY", &id, "", nil, req)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.ListPolicies(ctx, auth, req.BranchID)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, domain.NewNotFoundError("reorder policy")
}

// GenerateSuggestions computes transparent branch-level replenishment recommendations based on live stock,
// reservations, incoming POs, in-transit transfers, historical demand velocity, supplier lead time, and stock policies.
func (s *ReorderService) GenerateSuggestions(ctx context.Context, auth *domain.AuthContext, targetBranchID *uuid.UUID) ([]domain.ReorderSuggestion, error) {
	if targetBranchID != nil && !auth.CanAccessBranch(*targetBranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	var generated []domain.ReorderSuggestion
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		branchWhere := "organization_id = $1 AND is_active = TRUE"
		bArgs := []any{auth.OrganizationID}
		if !auth.AllBranchesAccess {
			branchWhere += " AND id = ANY($2)"
			bArgs = append(bArgs, auth.AllowedBranchIDs)
		} else if targetBranchID != nil {
			branchWhere += " AND id = $2"
			bArgs = append(bArgs, *targetBranchID)
		}

		bRows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id, name, default_warehouse_id FROM branches WHERE %s ORDER BY name`, branchWhere), bArgs...)
		if err != nil {
			return err
		}
		type brInfo struct {
			id    uuid.UUID
			name  string
			defWH *uuid.UUID
		}
		var branches []brInfo
		for bRows.Next() {
			var b brInfo
			if err := bRows.Scan(&b.id, &b.name, &b.defWH); err != nil {
				bRows.Close()
				return err
			}
			if targetBranchID == nil || b.id == *targetBranchID {
				branches = append(branches, b)
			}
		}
		bRows.Close()

		// Clear previous OPEN suggestions for evaluated branches before regenerating cleanly
		var evalBranchIDs []uuid.UUID
		for _, b := range branches {
			evalBranchIDs = append(evalBranchIDs, b.id)
		}
		if len(evalBranchIDs) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM reorder_suggestions
			WHERE organization_id = $1 AND status = 'OPEN' AND branch_id = ANY($2)
		`, auth.OrganizationID, evalBranchIDs); err != nil {
			return err
		}

		pRows, err := tx.Query(ctx, `
			SELECT p.id, p.sku, p.name, p.min_stock_level, p.reorder_point, p.max_stock_level,
				p.safety_stock, p.lead_time_days, p.purchase_price
			FROM products p
			WHERE p.organization_id = $1 AND p.is_active = TRUE
			ORDER BY p.name
		`, auth.OrganizationID)
		if err != nil {
			return err
		}
		type prodInfo struct {
			id            uuid.UUID
			sku           string
			name          string
			minStock      decimal.Decimal
			reorderPt     decimal.Decimal
			maxStock      decimal.Decimal
			safetyStock   decimal.Decimal
			leadTimeDays  int
			purchasePrice decimal.Decimal
		}
		var products []prodInfo
		for pRows.Next() {
			var p prodInfo
			if err := pRows.Scan(&p.id, &p.sku, &p.name, &p.minStock, &p.reorderPt, &p.maxStock, &p.safetyStock, &p.leadTimeDays, &p.purchasePrice); err != nil {
				pRows.Close()
				return err
			}
			products = append(products, p)
		}
		pRows.Close()

		for _, br := range branches {
			for _, pr := range products {
				// Look up policy (branch-specific override -> org-wide -> product defaults)
				var policyID *uuid.UUID
				var prefSupID *uuid.UUID
				policyType := "MIN_MAX"
				minStk, reorderPt, maxStk, safetyStk := pr.minStock, pr.reorderPt, pr.maxStock, pr.safetyStock
				leadDays := pr.leadTimeDays
				demandWindow := 30
				minOrderQty := decimal.NewFromInt(1)

				var pID uuid.UUID
				var pSup *uuid.UUID
				var pType string
				var pMin, pRop, pMax, pSaf, pMoq decimal.Decimal
				var pLead, pWin int
				err := tx.QueryRow(ctx, `
					SELECT id, preferred_supplier_id, policy_type, min_stock_level, reorder_point, max_stock_level, safety_stock, lead_time_days, demand_window_days, min_order_qty
					FROM reorder_policies
					WHERE organization_id = $1 AND product_id = $2 AND is_active = TRUE
					  AND (branch_id = $3 OR branch_id IS NULL)
					ORDER BY branch_id NULLS LAST
					LIMIT 1
				`, auth.OrganizationID, pr.id, br.id).Scan(&pID, &pSup, &pType, &pMin, &pRop, &pMax, &pSaf, &pLead, &pWin, &pMoq)
				if err == nil {
					policyID = &pID
					prefSupID = pSup
					policyType = pType
					minStk, reorderPt, maxStk, safetyStk = pMin, pRop, pMax, pSaf
					leadDays, demandWindow, minOrderQty = pLead, pWin, pMoq
				}

				if prefSupID == nil {
					var supID uuid.UUID
					var supLead int
					err := tx.QueryRow(ctx, `
						SELECT sp.supplier_id, CASE WHEN sp.lead_time_days > 0 THEN sp.lead_time_days ELSE sup.lead_time_days END
						FROM supplier_products sp
						JOIN suppliers sup ON sup.id = sp.supplier_id
						WHERE sp.organization_id = $1 AND sp.product_id = $2 AND sup.status = 'ACTIVE'
						ORDER BY sp.is_preferred DESC, sp.unit_cost ASC
						LIMIT 1
					`, auth.OrganizationID, pr.id).Scan(&supID, &supLead)
					if err == nil {
						prefSupID = &supID
						if supLead > 0 && policyID == nil {
							leadDays = supLead
						}
					}
				}

				var onHand, reserved, avail, incoming, inTransit decimal.Decimal
				_ = tx.QueryRow(ctx, `
					SELECT
						COALESCE(SUM(ib.on_hand_qty), 0),
						COALESCE(SUM(ib.reserved_qty), 0),
						COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0),
						COALESCE(SUM(ib.incoming_qty), 0),
						COALESCE(SUM(ib.in_transit_qty), 0)
					FROM inventory_balances ib
					LEFT JOIN inventory_batches b ON b.id = ib.batch_id
					WHERE ib.organization_id = $1 AND ib.branch_id = $2 AND ib.product_id = $3
				`, auth.OrganizationID, br.id, pr.id).Scan(&onHand, &reserved, &avail, &incoming, &inTransit)

				// Historical demand over demandWindow days
				var totalConsumption decimal.Decimal
				_ = tx.QueryRow(ctx, `
					SELECT COALESCE(SUM(ABS(quantity_change)), 0)
					FROM stock_ledger
					WHERE organization_id = $1 AND branch_id = $2 AND product_id = $3
					  AND balance_bucket = 'ON_HAND'
					  AND quantity_change < 0
					  AND transaction_type IN ('STOCK_ISSUE', 'TRANSFER_OUT', 'DAMAGE_RECORD', 'COUNT_ADJUSTMENT', 'STOCK_ADJUSTMENT')
					  AND transaction_date >= NOW() - ($4::int * INTERVAL '1 day')
				`, auth.OrganizationID, br.id, pr.id, demandWindow).Scan(&totalConsumption)

				avgDailyDemand := decimal.Zero
				if demandWindow > 0 && totalConsumption.IsPositive() {
					avgDailyDemand = totalConsumption.Div(decimal.NewFromInt(int64(demandWindow))).Round(4)
				}
				leadTimeDemand := avgDailyDemand.Mul(decimal.NewFromInt(int64(leadDays))).Round(4)
				effectiveProjected := avail.Add(incoming).Add(inTransit)

				// Dynamic reorder point uses max(configured reorder point, lead-time demand + safety stock)
				computedROP := leadTimeDemand.Add(safetyStk)
				dynamicROP := reorderPt
				if computedROP.GreaterThan(dynamicROP) {
					dynamicROP = computedROP
				}

				coverageDays := decimal.NewFromInt(999)
				if avgDailyDemand.IsPositive() {
					coverageDays = avail.Div(avgDailyDemand).Round(2)
				}

				urgency := "OK"
				suggestedQty := decimal.Zero
				var explanation string

				if dynamicROP.IsPositive() && effectiveProjected.LessThanOrEqual(dynamicROP) {
					if avail.LessThanOrEqual(safetyStk) || effectiveProjected.LessThan(leadTimeDemand) {
						urgency = "URGENT"
					} else {
						urgency = "REORDER"
					}
					switch policyType {
					case "FIXED_QTY":
						suggestedQty = minOrderQty
						if suggestedQty.LessThan(dynamicROP.Sub(effectiveProjected)) {
							suggestedQty = dynamicROP.Sub(effectiveProjected)
						}
					case "REORDER_POINT_EOQ":
						target := dynamicROP.Add(leadTimeDemand)
						if maxStk.IsPositive() && target.GreaterThan(maxStk) {
							target = maxStk
						}
						suggestedQty = target.Sub(effectiveProjected)
					default: // MIN_MAX
						target := maxStk
						if target.LessThanOrEqual(dynamicROP) {
							target = dynamicROP.Add(leadTimeDemand).Add(safetyStk)
						}
						suggestedQty = target.Sub(effectiveProjected)
					}
					if suggestedQty.LessThan(minOrderQty) {
						suggestedQty = minOrderQty
					}
					suggestedQty = suggestedQty.Round(0)
					if suggestedQty.IsPositive() {
						explanation = fmt.Sprintf(
							"Projected stock (%s = %s avail + %s incoming + %s in-transit) is at or below dynamic reorder point (%s = max(ROP %s, %s/day × %dd lead + %s safety)). Recommend ordering %s units.",
							effectiveProjected.StringFixed(0), avail.StringFixed(0), incoming.StringFixed(0), inTransit.StringFixed(0),
							dynamicROP.StringFixed(0), reorderPt.StringFixed(0), avgDailyDemand.StringFixed(2), leadDays, safetyStk.StringFixed(0),
							suggestedQty.StringFixed(0),
						)
					}
				} else if maxStk.IsPositive() && effectiveProjected.GreaterThan(maxStk) {
					urgency = "EXCESS"
					excess := effectiveProjected.Sub(maxStk)
					explanation = fmt.Sprintf(
						"Projected stock (%s) exceeds configured max stock (%s) by %s units (coverage: %s days).",
						effectiveProjected.StringFixed(0), maxStk.StringFixed(0), excess.StringFixed(0), coverageDays.StringFixed(1),
					)
				}

				if urgency == "OK" {
					continue
				}

				breakdown, _ := json.Marshal(map[string]any{
					"policy_type":          policyType,
					"min_stock_level":      minStk,
					"configured_rop":       reorderPt,
					"max_stock_level":      maxStk,
					"safety_stock":         safetyStk,
					"demand_window_days":   demandWindow,
					"historical_outbound":  totalConsumption,
					"avg_daily_demand":     avgDailyDemand,
					"lead_time_days":       leadDays,
					"lead_time_demand":     leadTimeDemand,
					"dynamic_reorder_point": dynamicROP,
					"formula":              "effective_projected = available + incoming + in_transit; dynamic_rop = max(configured_rop, avg_daily_demand * lead_time + safety_stock)",
				})

				var sugID uuid.UUID
				if err := tx.QueryRow(ctx, `
					INSERT INTO reorder_suggestions (
						organization_id, branch_id, warehouse_id, product_id, preferred_supplier_id, policy_id,
						on_hand_qty, reserved_qty, available_qty, incoming_qty, in_transit_qty, effective_projected_qty,
						avg_daily_demand, lead_time_days, lead_time_demand, dynamic_reorder_point, stock_coverage_days,
						suggested_qty, urgency, explanation, calculation_breakdown, status
					) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,'OPEN')
					RETURNING id
				`, auth.OrganizationID, br.id, br.defWH, pr.id, prefSupID, policyID,
					onHand, reserved, avail, incoming, inTransit, effectiveProjected,
					avgDailyDemand, leadDays, leadTimeDemand, dynamicROP, coverageDays,
					suggestedQty, urgency, explanation, breakdown).Scan(&sugID); err != nil {
					return err
				}
			}
		}

		return repository.WriteAuditFromAuth(ctx, tx, auth, targetBranchID, "GENERATE_REORDER_SUGGESTIONS", "REORDER_SUGGESTION", nil, "", nil, map[string]any{"branches": evalBranchIDs})
	})
	if err != nil {
		return nil, err
	}

	page, err := s.ListSuggestions(ctx, auth, targetBranchID, "", "OPEN", domain.PaginationParams{Page: 1, PageSize: 200})
	if err != nil {
		return nil, err
	}
	generated = page.Items
	return generated, nil
}

func (s *ReorderService) ListSuggestions(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID, urgency, status string, p domain.PaginationParams) (domain.PageResult[domain.ReorderSuggestion], error) {
	p.Normalize()
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return domain.PageResult[domain.ReorderSuggestion]{}, domain.NewForbiddenError("you do not have access to this branch")
	}
	where := []string{"rs.organization_id = $1"}
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		where = append(where, fmt.Sprintf("rs.branch_id = ANY($%d)", idx))
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		where = append(where, fmt.Sprintf("rs.branch_id = $%d", idx))
		args = append(args, *branchID)
		idx++
	}
	if urgency != "" {
		where = append(where, fmt.Sprintf("rs.urgency = $%d", idx))
		args = append(args, urgency)
		idx++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("rs.status = $%d", idx))
		args = append(args, status)
		idx++
	}
	if p.Search != "" {
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR p.sku ILIKE $%d OR br.name ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+p.Search+"%")
		idx++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM reorder_suggestions rs JOIN products p ON p.id = rs.product_id JOIN branches br ON br.id = rs.branch_id WHERE %s
	`, whereSQL), args...).Scan(&total); err != nil {
		return domain.PageResult[domain.ReorderSuggestion]{}, err
	}

	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT rs.id, rs.organization_id, rs.branch_id, br.name, rs.warehouse_id, COALESCE(w.name,''),
			rs.product_id, p.sku, p.name, rs.preferred_supplier_id, COALESCE(sup.business_name,''),
			rs.policy_id, rs.on_hand_qty, rs.reserved_qty, rs.available_qty, rs.incoming_qty, rs.in_transit_qty,
			rs.effective_projected_qty, rs.avg_daily_demand, rs.lead_time_days, rs.lead_time_demand,
			rs.dynamic_reorder_point, rs.stock_coverage_days, rs.suggested_qty,
			COALESCE(sp.unit_cost, p.purchase_price),
			(CURRENT_DATE + rs.lead_time_days)::text,
			rs.urgency, rs.explanation, rs.calculation_breakdown, rs.status, rs.converted_po_id,
			rs.generated_at, rs.updated_at
		FROM reorder_suggestions rs
		JOIN branches br ON br.id = rs.branch_id
		JOIN products p ON p.id = rs.product_id
		LEFT JOIN warehouses w ON w.id = rs.warehouse_id
		LEFT JOIN suppliers sup ON sup.id = rs.preferred_supplier_id
		LEFT JOIN supplier_products sp ON sp.supplier_id = rs.preferred_supplier_id AND sp.product_id = rs.product_id
		WHERE %s
		ORDER BY CASE rs.urgency WHEN 'URGENT' THEN 1 WHEN 'REORDER' THEN 2 WHEN 'EXCESS' THEN 3 ELSE 4 END,
			rs.stock_coverage_days ASC, p.name ASC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1), append(args, p.PageSize, p.Offset())...)
	if err != nil {
		return domain.PageResult[domain.ReorderSuggestion]{}, err
	}
	defer rows.Close()

	var list []domain.ReorderSuggestion
	for rows.Next() {
		var r domain.ReorderSuggestion
		if err := rows.Scan(
			&r.ID, &r.OrganizationID, &r.BranchID, &r.BranchName, &r.WarehouseID, &r.WarehouseName,
			&r.ProductID, &r.ProductSKU, &r.ProductName, &r.PreferredSupplierID, &r.SupplierName,
			&r.PolicyID, &r.OnHandQty, &r.ReservedQty, &r.AvailableQty, &r.IncomingQty, &r.InTransitQty,
			&r.EffectiveProjectedQty, &r.AvgDailyDemand, &r.LeadTimeDays, &r.LeadTimeDemand,
			&r.DynamicReorderPoint, &r.StockCoverageDays, &r.SuggestedQty,
			&r.EstimatedUnitCost, &r.EstimatedReplenishDate,
			&r.Urgency, &r.Explanation, &r.CalculationBreakdown, &r.Status, &r.ConvertedPOID,
			&r.GeneratedAt, &r.UpdatedAt,
		); err != nil {
			return domain.PageResult[domain.ReorderSuggestion]{}, err
		}
		list = append(list, r)
	}
	return domain.NewPageResult(list, total, p.Page, p.PageSize), rows.Err()
}

type ConvertSuggestionsRequest struct {
	SuggestionIDs []uuid.UUID `json:"suggestion_ids" validate:"required,min=1"`
	SupplierID    *uuid.UUID  `json:"supplier_id"`
}

// ConvertToDraftPOs groups selected open suggestions by (supplier, branch) and generates DRAFT purchase orders.
func (s *ReorderService) ConvertToDraftPOs(ctx context.Context, auth *domain.AuthContext, req ConvertSuggestionsRequest) ([]domain.PurchaseOrder, error) {
	type sugRow struct {
		id         uuid.UUID
		branchID   uuid.UUID
		whID       *uuid.UUID
		productID  uuid.UUID
		supplierID *uuid.UUID
		qty        decimal.Decimal
		unitCost   decimal.Decimal
		leadDays   int
	}

	var rowsData []sugRow
	rows, err := s.pool.Query(ctx, `
		SELECT rs.id, rs.branch_id, rs.warehouse_id, rs.product_id, rs.preferred_supplier_id, rs.suggested_qty,
			COALESCE(sp.unit_cost, p.purchase_price), rs.lead_time_days
		FROM reorder_suggestions rs
		JOIN products p ON p.id = rs.product_id
		LEFT JOIN supplier_products sp ON sp.supplier_id = COALESCE($3, rs.preferred_supplier_id) AND sp.product_id = rs.product_id
		WHERE rs.organization_id = $1 AND rs.id = ANY($2) AND rs.status = 'OPEN' AND rs.suggested_qty > 0
	`, auth.OrganizationID, req.SuggestionIDs, req.SupplierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r sugRow
		if err := rows.Scan(&r.id, &r.branchID, &r.whID, &r.productID, &r.supplierID, &r.qty, &r.unitCost, &r.leadDays); err != nil {
			return nil, err
		}
		if !auth.CanAccessBranch(r.branchID) {
			return nil, domain.NewForbiddenError("you do not have access to one of the selected branches")
		}
		if req.SupplierID != nil {
			r.supplierID = req.SupplierID
		}
		if r.supplierID == nil {
			return nil, domain.NewValidationError("a supplier must be assigned to convert reorder suggestions into a purchase order")
		}
		rowsData = append(rowsData, r)
	}
	if len(rowsData) == 0 {
		return nil, domain.NewValidationError("no eligible OPEN reorder suggestions with positive suggested quantity were found")
	}

	type groupKey struct {
		supID uuid.UUID
		brID  uuid.UUID
	}
	groups := make(map[groupKey][]sugRow)
	for _, r := range rowsData {
		k := groupKey{supID: *r.supplierID, brID: r.branchID}
		groups[k] = append(groups[k], r)
	}

	var createdPOs []domain.PurchaseOrder
	for k, items := range groups {
		var whID uuid.UUID
		if items[0].whID != nil {
			whID = *items[0].whID
		} else {
			if err := s.pool.QueryRow(ctx, `
				SELECT id FROM warehouses WHERE branch_id = $1 AND is_active = TRUE ORDER BY is_default DESC, created_at ASC LIMIT 1
			`, k.brID).Scan(&whID); err != nil {
				return nil, domain.NewValidationError("no active warehouse found for destination branch")
			}
		}

		maxLead := 7
		var poItems []PurchaseOrderItemInput
		var sugIDs []uuid.UUID
		for _, it := range items {
			if it.leadDays > maxLead {
				maxLead = it.leadDays
			}
			poItems = append(poItems, PurchaseOrderItemInput{
				ProductID:  it.productID,
				OrderedQty: it.qty,
				UnitCost:   it.unitCost,
			})
			sugIDs = append(sugIDs, it.id)
		}
		expDate := time.Now().UTC().AddDate(0, 0, maxLead).Format("2006-01-02")
		po, err := s.poSvc.CreatePurchaseOrder(ctx, auth, PurchaseOrderRequest{
			SupplierID:           k.supID,
			BranchID:             k.brID,
			WarehouseID:          whID,
			ExpectedDeliveryDate: &expDate,
			Notes:                "Auto-drafted from Reorder Intelligence recommendations (requires formal review & approval)",
			Items:                poItems,
		})
		if err != nil {
			return nil, err
		}

		_, _ = s.pool.Exec(ctx, `
			UPDATE reorder_suggestions SET status = 'CONVERTED_TO_PO', converted_po_id = $1 WHERE id = ANY($2)
		`, po.ID, sugIDs)
		createdPOs = append(createdPOs, *po)
	}
	return createdPOs, nil
}
