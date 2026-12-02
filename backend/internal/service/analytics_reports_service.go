package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type AnalyticsReportsService struct {
	pool *pgxpool.Pool
}

func NewAnalyticsReportsService(pool *pgxpool.Pool) *AnalyticsReportsService {
	return &AnalyticsReportsService{pool: pool}
}

type DashboardMetrics struct {
	TotalInventoryValue     decimal.Decimal        `json:"total_inventory_value"`
	TotalSKUs               int                    `json:"total_skus"`
	TotalOnHandUnits        decimal.Decimal        `json:"total_on_hand_units"`
	AvailableInventory      decimal.Decimal        `json:"available_inventory"`
	LowStockProducts        int                    `json:"low_stock_products"`
	NearExpiryProducts      int                    `json:"near_expiry_products"`
	ExpiredInventory        int                    `json:"expired_inventory"`
	PendingPurchaseOrders   int                    `json:"pending_purchase_orders"`
	PendingGRNs             int                    `json:"pending_grns"`
	PendingStockTransfers   int                    `json:"pending_stock_transfers"`
	InTransitStock          decimal.Decimal        `json:"in_transit_stock"`
	MonthlyProcurementValue decimal.Decimal        `json:"monthly_procurement_value"`
	StockMovementVolume     decimal.Decimal        `json:"stock_movement_volume"`
	ValueByBranch           []BranchValuePoint     `json:"inventory_value_by_branch"`
	StockByCategory         []CategoryStockPoint   `json:"stock_by_category"`
	MonthlyPurchaseTrends   []MonthlyTrendPoint    `json:"monthly_purchase_trends"`
	StockMovementTrends     []MovementTrendPoint   `json:"stock_movement_trends"`
	BranchComparison        []BranchPerfPoint      `json:"branch_comparison"`
	ExpiryAnalysis          []ExpiryBucketPoint    `json:"expiry_analysis"`
	SupplierComparison      []SupplierPerfPoint    `json:"supplier_comparison"`
}

type BranchValuePoint struct {
	BranchID   uuid.UUID       `json:"branch_id"`
	BranchName string          `json:"branch_name"`
	Value      decimal.Decimal `json:"value"`
	Units      decimal.Decimal `json:"units"`
}

type CategoryStockPoint struct {
	Category string          `json:"category"`
	Units    decimal.Decimal `json:"units"`
	Value    decimal.Decimal `json:"value"`
}

type MonthlyTrendPoint struct {
	Month string          `json:"month"`
	Value decimal.Decimal `json:"value"`
	Count int             `json:"count"`
}

type MovementTrendPoint struct {
	Date     string          `json:"date"`
	Inbound  decimal.Decimal `json:"inbound"`
	Outbound decimal.Decimal `json:"outbound"`
	Transfer decimal.Decimal `json:"transfer"`
}

type BranchPerfPoint struct {
	BranchName       string          `json:"branch_name"`
	StockValue       decimal.Decimal `json:"stock_value"`
	AvailableUnits   decimal.Decimal `json:"available_units"`
	InTransitUnits   decimal.Decimal `json:"in_transit_units"`
	LowStockSKUs     int             `json:"low_stock_skus"`
}

type ExpiryBucketPoint struct {
	Bucket string          `json:"bucket"`
	Units  decimal.Decimal `json:"units"`
	Value  decimal.Decimal `json:"value"`
	Count  int             `json:"count"`
}

type SupplierPerfPoint struct {
	SupplierName string          `json:"supplier_name"`
	TotalValue   decimal.Decimal `json:"total_value"`
	POCount      int             `json:"po_count"`
}

func (s *AnalyticsReportsService) GetDashboard(ctx context.Context, auth *domain.AuthContext, branchID *uuid.UUID) (*DashboardMetrics, error) {
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	bFilter := "ib.organization_id = $1"
	args := []any{auth.OrganizationID}
	idx := 2
	if !auth.AllBranchesAccess {
		bFilter += fmt.Sprintf(" AND ib.branch_id = ANY($%d)", idx)
		args = append(args, auth.AllowedBranchIDs)
		idx++
	}
	if branchID != nil {
		bFilter += fmt.Sprintf(" AND ib.branch_id = $%d", idx)
		args = append(args, *branchID)
		idx++
	}

	m := &DashboardMetrics{
		ValueByBranch:         []BranchValuePoint{},
		StockByCategory:       []CategoryStockPoint{},
		MonthlyPurchaseTrends: []MonthlyTrendPoint{},
		StockMovementTrends:   []MovementTrendPoint{},
		BranchComparison:      []BranchPerfPoint{},
		ExpiryAnalysis:        []ExpiryBucketPoint{},
		SupplierComparison:    []SupplierPerfPoint{},
	}

	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0),
			COUNT(DISTINCT ib.product_id) FILTER (WHERE ib.on_hand_qty > 0),
			COALESCE(SUM(ib.on_hand_qty), 0),
			COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0),
			COALESCE(SUM(ib.in_transit_qty), 0)
		FROM inventory_balances ib
		LEFT JOIN inventory_batches b ON b.id = ib.batch_id
		WHERE %s
	`, bFilter), args...).Scan(&m.TotalInventoryValue, &m.TotalSKUs, &m.TotalOnHandUnits, &m.AvailableInventory, &m.InTransitStock)

	// Low stock count (respecting branch scope)
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		WITH prod_avail AS (
			SELECT p.id, p.reorder_point,
				COALESCE(SUM(CASE WHEN b.id IS NULL OR (b.status = 'ACTIVE' AND (b.expiry_date IS NULL OR b.expiry_date >= CURRENT_DATE)) THEN ib.available_qty ELSE 0 END), 0) AS avail
			FROM products p
			LEFT JOIN inventory_balances ib ON ib.product_id = p.id AND (%s)
			LEFT JOIN inventory_batches b ON b.id = ib.batch_id
			WHERE p.organization_id = $1 AND p.is_active = TRUE AND p.reorder_point > 0
			GROUP BY p.id, p.reorder_point
		)
		SELECT COUNT(*) FROM prod_avail WHERE avail <= reorder_point
	`, strings.ReplaceAll(bFilter, "ib.organization_id = $1", "1=1")), args...).Scan(&m.LowStockProducts)

	// Expiry counts
	btFilter := strings.ReplaceAll(bFilter, "ib.", "bt.")
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		WITH b_qty AS (
			SELECT bt.id, bt.status, bt.expiry_date, COALESCE(SUM(ib.on_hand_qty), 0) AS qty
			FROM inventory_batches bt
			LEFT JOIN inventory_balances ib ON ib.batch_id = bt.id
			WHERE %s
			GROUP BY bt.id
		)
		SELECT
			COUNT(*) FILTER (WHERE status = 'ACTIVE' AND expiry_date >= CURRENT_DATE AND expiry_date <= CURRENT_DATE + 30 AND qty > 0),
			COUNT(*) FILTER (WHERE (status = 'EXPIRED' OR (expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)) AND qty > 0)
		FROM b_qty
	`, btFilter), args...).Scan(&m.NearExpiryProducts, &m.ExpiredInventory)

	// Pending POs, GRNs, Monthly procurement
	poFilter := strings.ReplaceAll(bFilter, "ib.", "po.")
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COUNT(*) FILTER (WHERE po.status IN ('DRAFT','SUBMITTED','APPROVED','PARTIALLY_RECEIVED')),
			COALESCE(SUM(po.grand_total) FILTER (WHERE po.status IN ('APPROVED','PARTIALLY_RECEIVED','FULLY_RECEIVED','CLOSED') AND po.order_date >= date_trunc('month', CURRENT_DATE)), 0)
		FROM purchase_orders po
		WHERE %s
	`, poFilter), args...).Scan(&m.PendingPurchaseOrders, &m.MonthlyProcurementValue)

	grnFilter := strings.ReplaceAll(bFilter, "ib.", "g.")
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM goods_received_notes g WHERE %s AND g.status = 'DRAFT'`, grnFilter), args...).Scan(&m.PendingGRNs)

	// Transfers
	trWhere := "st.organization_id = $1"
	if !auth.AllBranchesAccess {
		trWhere += " AND (st.source_branch_id = ANY($2) OR st.destination_branch_id = ANY($2))"
	} else if branchID != nil {
		trWhere += " AND (st.source_branch_id = $2 OR st.destination_branch_id = $2)"
	}
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM stock_transfers st WHERE %s AND st.status IN ('DRAFT','SUBMITTED','APPROVED','DISPATCHED','PARTIALLY_RECEIVED')
	`, trWhere), args...).Scan(&m.PendingStockTransfers)

	// 30d movement volume
	slFilter := strings.ReplaceAll(bFilter, "ib.", "sl.")
	_ = s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(ABS(sl.quantity_change)), 0)
		FROM stock_ledger sl
		WHERE %s AND sl.balance_bucket = 'ON_HAND' AND sl.transaction_date >= NOW() - INTERVAL '30 days'
	`, slFilter), args...).Scan(&m.StockMovementVolume)

	// Chart 1: Inventory Value by Branch
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT br.id, br.name, COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0), COALESCE(SUM(ib.on_hand_qty), 0)
		FROM branches br
		LEFT JOIN inventory_balances ib ON ib.branch_id = br.id AND (%s)
		WHERE br.organization_id = $1 AND br.is_active = TRUE
		GROUP BY br.id, br.name
		ORDER BY 3 DESC
	`, bFilter), args...); err == nil {
		for rows.Next() {
			var pt BranchValuePoint
			if err := rows.Scan(&pt.BranchID, &pt.BranchName, &pt.Value, &pt.Units); err == nil {
				m.ValueByBranch = append(m.ValueByBranch, pt)
			}
		}
		rows.Close()
	}

	// Chart 2: Stock by Category
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT COALESCE(c.name, 'Uncategorized'), COALESCE(SUM(ib.on_hand_qty), 0), COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0)
		FROM inventory_balances ib
		JOIN products p ON p.id = ib.product_id
		LEFT JOIN product_categories c ON c.id = p.category_id
		WHERE %s AND ib.on_hand_qty > 0
		GROUP BY COALESCE(c.name, 'Uncategorized')
		ORDER BY 3 DESC
	`, bFilter), args...); err == nil {
		for rows.Next() {
			var pt CategoryStockPoint
			if err := rows.Scan(&pt.Category, &pt.Units, &pt.Value); err == nil {
				m.StockByCategory = append(m.StockByCategory, pt)
			}
		}
		rows.Close()
	}

	// Chart 3: Monthly Purchase Trends (last 6 months)
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT to_char(date_trunc('month', po.order_date), 'YYYY-MM') AS mo,
			COALESCE(SUM(po.grand_total), 0), COUNT(*)
		FROM purchase_orders po
		WHERE %s AND po.status NOT IN ('CANCELLED','REJECTED') AND po.order_date >= CURRENT_DATE - INTERVAL '6 months'
		GROUP BY 1
		ORDER BY 1 ASC
	`, poFilter), args...); err == nil {
		for rows.Next() {
			var pt MonthlyTrendPoint
			if err := rows.Scan(&pt.Month, &pt.Value, &pt.Count); err == nil {
				m.MonthlyPurchaseTrends = append(m.MonthlyPurchaseTrends, pt)
			}
		}
		rows.Close()
	}

	// Chart 4: Stock Movement Trends (last 14 days)
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT to_char(sl.transaction_date::date, 'YYYY-MM-DD') AS dt,
			COALESCE(SUM(sl.quantity_change) FILTER (WHERE sl.transaction_type IN ('PURCHASE_RECEIPT') AND sl.quantity_change > 0), 0),
			COALESCE(SUM(ABS(sl.quantity_change)) FILTER (WHERE sl.transaction_type IN ('STOCK_ISSUE','DAMAGE_RECORD') AND sl.quantity_change < 0), 0),
			COALESCE(SUM(ABS(sl.quantity_change)) FILTER (WHERE sl.transaction_type IN ('TRANSFER_OUT','TRANSFER_IN')), 0)
		FROM stock_ledger sl
		WHERE %s AND sl.balance_bucket = 'ON_HAND' AND sl.transaction_date >= NOW() - INTERVAL '14 days'
		GROUP BY 1
		ORDER BY 1 ASC
	`, slFilter), args...); err == nil {
		for rows.Next() {
			var pt MovementTrendPoint
			if err := rows.Scan(&pt.Date, &pt.Inbound, &pt.Outbound, &pt.Transfer); err == nil {
				m.StockMovementTrends = append(m.StockMovementTrends, pt)
			}
		}
		rows.Close()
	}

	// Chart 5: Branch Comparison
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT br.name,
			COALESCE(SUM(ib.on_hand_qty * ib.avg_unit_cost), 0),
			COALESCE(SUM(ib.available_qty), 0),
			COALESCE(SUM(ib.in_transit_qty), 0),
			COUNT(DISTINCT ib.product_id) FILTER (WHERE p.reorder_point > 0 AND ib.available_qty <= p.reorder_point)
		FROM branches br
		LEFT JOIN inventory_balances ib ON ib.branch_id = br.id AND (%s)
		LEFT JOIN products p ON p.id = ib.product_id
		WHERE br.organization_id = $1 AND br.is_active = TRUE
		GROUP BY br.name
		ORDER BY 2 DESC
	`, bFilter), args...); err == nil {
		for rows.Next() {
			var pt BranchPerfPoint
			if err := rows.Scan(&pt.BranchName, &pt.StockValue, &pt.AvailableUnits, &pt.InTransitUnits, &pt.LowStockSKUs); err == nil {
				m.BranchComparison = append(m.BranchComparison, pt)
			}
		}
		rows.Close()
	}

	// Chart 6: Expiry Analysis Buckets
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		WITH b_sum AS (
			SELECT bt.id, bt.expiry_date, bt.status, bt.unit_cost, COALESCE(SUM(ib.on_hand_qty), 0) AS qty
			FROM inventory_batches bt
			LEFT JOIN inventory_balances ib ON ib.batch_id = bt.id
			WHERE %s AND bt.expiry_date IS NOT NULL
			GROUP BY bt.id
			HAVING COALESCE(SUM(ib.on_hand_qty), 0) > 0
		),
		tagged AS (
			SELECT
				CASE
					WHEN expiry_date < CURRENT_DATE OR status = 'EXPIRED' THEN 'Expired'
					WHEN expiry_date <= CURRENT_DATE + 30 THEN '0-30 Days'
					WHEN expiry_date <= CURRENT_DATE + 90 THEN '31-90 Days'
					ELSE '90+ Days'
				END AS bucket,
				qty, (qty * unit_cost) AS val
			FROM b_sum
		)
		SELECT bucket, COALESCE(SUM(qty), 0), COALESCE(SUM(val), 0), COUNT(*)
		FROM tagged
		GROUP BY bucket
	`, btFilter), args...); err == nil {
		for rows.Next() {
			var pt ExpiryBucketPoint
			if err := rows.Scan(&pt.Bucket, &pt.Units, &pt.Value, &pt.Count); err == nil {
				m.ExpiryAnalysis = append(m.ExpiryAnalysis, pt)
			}
		}
		rows.Close()
	}

	// Chart 7: Supplier Procurement Comparison
	if rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT sup.business_name, COALESCE(SUM(po.grand_total), 0), COUNT(po.id)
		FROM suppliers sup
		JOIN purchase_orders po ON po.supplier_id = sup.id
		WHERE %s AND po.status NOT IN ('CANCELLED','REJECTED')
		GROUP BY sup.business_name
		ORDER BY 2 DESC
		LIMIT 10
	`, poFilter), args...); err == nil {
		for rows.Next() {
			var pt SupplierPerfPoint
			if err := rows.Scan(&pt.SupplierName, &pt.TotalValue, &pt.POCount); err == nil {
				m.SupplierComparison = append(m.SupplierComparison, pt)
			}
		}
		rows.Close()
	}

	return m, nil
}

type ReportFilter struct {
	ReportType string
	BranchID   *uuid.UUID
	WarehouseID *uuid.UUID
	ProductID  *uuid.UUID
	DateFrom   *time.Time
	DateTo     *time.Time
}

type ReportTable struct {
	ReportType  string            `json:"report_type"`
	Title       string            `json:"title"`
	GeneratedAt time.Time         `json:"generated_at"`
	Headers     []string          `json:"headers"`
	Rows        [][]string        `json:"rows"`
	Summary     map[string]string `json:"summary"`
}

func (s *AnalyticsReportsService) GenerateReport(ctx context.Context, auth *domain.AuthContext, f ReportFilter) (*ReportTable, error) {
	if f.BranchID != nil && !auth.CanAccessBranch(*f.BranchID) {
		return nil, domain.NewForbiddenError("you do not have access to this branch")
	}

	rep := &ReportTable{
		ReportType:  f.ReportType,
		GeneratedAt: time.Now().UTC(),
		Rows:        [][]string{},
		Summary:     map[string]string{},
	}

	buildBranchScope := func(alias string, startIdx int) (string, []any, int) {
		clauses := []string{fmt.Sprintf("%s.organization_id = $1", alias)}
		args := []any{auth.OrganizationID}
		idx := startIdx
		if !auth.AllBranchesAccess {
			clauses = append(clauses, fmt.Sprintf("%s.branch_id = ANY($%d)", alias, idx))
			args = append(args, auth.AllowedBranchIDs)
			idx++
		}
		if f.BranchID != nil {
			clauses = append(clauses, fmt.Sprintf("%s.branch_id = $%d", alias, idx))
			args = append(args, *f.BranchID)
			idx++
		}
		return strings.Join(clauses, " AND "), args, idx
	}

	switch f.ReportType {
	case "current_stock", "branch_stock", "warehouse_stock", "inventory_valuation":
		rep.Title = map[string]string{
			"current_stock":       "Current Stock Report",
			"branch_stock":        "Branch-Wise Stock Report",
			"warehouse_stock":     "Warehouse-Wise Stock Report",
			"inventory_valuation": "Inventory Valuation Report",
		}[f.ReportType]
		where, args, idx := buildBranchScope("ib", 2)
		if f.WarehouseID != nil {
			where += fmt.Sprintf(" AND ib.warehouse_id = $%d", idx)
			args = append(args, *f.WarehouseID)
			idx++
		}
		if f.ProductID != nil {
			where += fmt.Sprintf(" AND ib.product_id = $%d", idx)
			args = append(args, *f.ProductID)
		}
		rep.Headers = []string{"Branch", "Warehouse", "SKU", "Product", "Batch", "On Hand", "Reserved", "Available", "Incoming", "In Transit", "Unit Cost", "Stock Value"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT br.name, w.name, p.sku, p.name, COALESCE(b.batch_number,'-'),
				ib.on_hand_qty, ib.reserved_qty, ib.available_qty, ib.incoming_qty, ib.in_transit_qty,
				ib.avg_unit_cost, (ib.on_hand_qty * ib.avg_unit_cost)
			FROM inventory_balances ib
			JOIN branches br ON br.id = ib.branch_id
			JOIN warehouses w ON w.id = ib.warehouse_id
			JOIN products p ON p.id = ib.product_id
			LEFT JOIN inventory_batches b ON b.id = ib.batch_id
			WHERE %s AND (ib.on_hand_qty > 0 OR ib.incoming_qty > 0 OR ib.in_transit_qty > 0)
			ORDER BY br.name, w.name, p.sku
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		totalVal := decimal.Zero
		totalUnits := decimal.Zero
		for rows.Next() {
			var br, wh, sku, name, batch string
			var oh, res, av, inc, tr, cost, val decimal.Decimal
			if err := rows.Scan(&br, &wh, &sku, &name, &batch, &oh, &res, &av, &inc, &tr, &cost, &val); err != nil {
				return nil, err
			}
			totalVal = totalVal.Add(val)
			totalUnits = totalUnits.Add(oh)
			rep.Rows = append(rep.Rows, []string{br, wh, sku, name, batch, oh.StringFixed(2), res.StringFixed(2), av.StringFixed(2), inc.StringFixed(2), tr.StringFixed(2), cost.StringFixed(2), val.StringFixed(2)})
		}
		rep.Summary["total_on_hand_units"] = totalUnits.StringFixed(2)
		rep.Summary["total_valuation"] = totalVal.StringFixed(2)

	case "stock_ledger", "product_movement":
		rep.Title = "Stock Ledger & Product Movement Report"
		where, args, idx := buildBranchScope("sl", 2)
		if f.ProductID != nil {
			where += fmt.Sprintf(" AND sl.product_id = $%d", idx)
			args = append(args, *f.ProductID)
			idx++
		}
		if f.DateFrom != nil {
			where += fmt.Sprintf(" AND sl.transaction_date >= $%d", idx)
			args = append(args, *f.DateFrom)
			idx++
		}
		if f.DateTo != nil {
			where += fmt.Sprintf(" AND sl.transaction_date <= $%d", idx)
			args = append(args, *f.DateTo)
		}
		rep.Headers = []string{"Txn #", "Date", "Branch", "Warehouse", "SKU", "Product", "Type", "Bucket", "Qty Change", "Balance After", "Reference"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT sl.transaction_number, to_char(sl.transaction_date, 'YYYY-MM-DD HH24:MI'), br.name, w.name,
				sl.sku, p.name, sl.transaction_type, sl.balance_bucket, sl.quantity_change, sl.balance_after, sl.reference_number
			FROM stock_ledger sl
			JOIN branches br ON br.id = sl.branch_id
			JOIN warehouses w ON w.id = sl.warehouse_id
			JOIN products p ON p.id = sl.product_id
			WHERE %s
			ORDER BY sl.created_at DESC
			LIMIT 500
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var txn, dt, br, wh, sku, pn, tt, bk, ref string
			var chg, bal decimal.Decimal
			if err := rows.Scan(&txn, &dt, &br, &wh, &sku, &pn, &tt, &bk, &chg, &bal, &ref); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{txn, dt, br, wh, sku, pn, tt, bk, chg.StringFixed(2), bal.StringFixed(2), ref})
		}
		rep.Summary["row_count"] = fmt.Sprintf("%d", len(rep.Rows))

	case "batch_stock", "expiry":
		rep.Title = "Batch & Expiry Report"
		where, args, _ := buildBranchScope("b", 2)
		rep.Headers = []string{"Branch", "Warehouse", "SKU", "Product", "Batch #", "Mfg Date", "Expiry Date", "Status", "On Hand", "Available", "Valuation"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT br.name, w.name, p.sku, p.name, b.batch_number,
				COALESCE(b.manufacturing_date::text,'-'), COALESCE(b.expiry_date::text,'-'),
				CASE WHEN b.status = 'ACTIVE' AND b.expiry_date IS NOT NULL AND b.expiry_date < CURRENT_DATE THEN 'EXPIRED' ELSE b.status END,
				COALESCE(SUM(ib.on_hand_qty), 0), COALESCE(SUM(ib.available_qty), 0), COALESCE(SUM(ib.on_hand_qty * b.unit_cost), 0)
			FROM inventory_batches b
			JOIN branches br ON br.id = b.branch_id
			JOIN warehouses w ON w.id = b.warehouse_id
			JOIN products p ON p.id = b.product_id
			LEFT JOIN inventory_balances ib ON ib.batch_id = b.id
			WHERE %s
			GROUP BY br.name, w.name, p.sku, p.name, b.batch_number, b.manufacturing_date, b.expiry_date, b.status
			ORDER BY b.expiry_date ASC NULLS LAST
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var br, wh, sku, pn, bno, mfg, exp, st string
			var oh, av, val decimal.Decimal
			if err := rows.Scan(&br, &wh, &sku, &pn, &bno, &mfg, &exp, &st, &oh, &av, &val); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{br, wh, sku, pn, bno, mfg, exp, st, oh.StringFixed(2), av.StringFixed(2), val.StringFixed(2)})
		}

	case "purchase_orders":
		rep.Title = "Purchase Orders Report"
		where, args, _ := buildBranchScope("po", 2)
		rep.Headers = []string{"PO #", "Order Date", "Expected Delivery", "Supplier", "Branch", "Status", "Grand Total"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT po.po_number, po.order_date::text, COALESCE(po.expected_delivery_date::text,'-'), sup.business_name, br.name, po.status, po.grand_total
			FROM purchase_orders po
			JOIN suppliers sup ON sup.id = po.supplier_id
			JOIN branches br ON br.id = po.branch_id
			WHERE %s
			ORDER BY po.order_date DESC
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		tot := decimal.Zero
		for rows.Next() {
			var pno, od, ed, sup, br, st string
			var gt decimal.Decimal
			if err := rows.Scan(&pno, &od, &ed, &sup, &br, &st, &gt); err != nil {
				return nil, err
			}
			tot = tot.Add(gt)
			rep.Rows = append(rep.Rows, []string{pno, od, ed, sup, br, st, gt.StringFixed(2)})
		}
		rep.Summary["total_po_value"] = tot.StringFixed(2)

	case "grns":
		rep.Title = "Goods Received Notes Report"
		where, args, _ := buildBranchScope("g", 2)
		rep.Headers = []string{"GRN #", "Received Date", "PO #", "Supplier", "Branch", "Delivery Ref", "Status"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT g.grn_number, g.received_date::text, po.po_number, sup.business_name, br.name, g.supplier_delivery_ref, g.status
			FROM goods_received_notes g
			JOIN purchase_orders po ON po.id = g.purchase_order_id
			JOIN suppliers sup ON sup.id = g.supplier_id
			JOIN branches br ON br.id = g.branch_id
			WHERE %s
			ORDER BY g.received_date DESC
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var gno, rd, pno, sup, br, dref, st string
			if err := rows.Scan(&gno, &rd, &pno, &sup, &br, &dref, &st); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{gno, rd, pno, sup, br, dref, st})
		}

	case "supplier_performance":
		rep.Title = "Supplier Performance Report"
		where, args, _ := buildBranchScope("po", 2)
		rep.Headers = []string{"Supplier Code", "Business Name", "Status", "Lead Time (d)", "PO Count", "Total Value", "GRNs Posted"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT sup.supplier_code, sup.business_name, sup.status, sup.lead_time_days,
				COUNT(DISTINCT po.id), COALESCE(SUM(po.grand_total), 0),
				COUNT(DISTINCT g.id) FILTER (WHERE g.status = 'POSTED')
			FROM suppliers sup
			LEFT JOIN purchase_orders po ON po.supplier_id = sup.id AND (%s)
			LEFT JOIN goods_received_notes g ON g.purchase_order_id = po.id
			WHERE sup.organization_id = $1
			GROUP BY sup.id
			ORDER BY 6 DESC
		`, strings.ReplaceAll(where, "po.organization_id = $1", "1=1")), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var code, name, st string
			var lt, poCnt, grnCnt int
			var val decimal.Decimal
			if err := rows.Scan(&code, &name, &st, &lt, &poCnt, &val, &grnCnt); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{code, name, st, fmt.Sprintf("%d", lt), fmt.Sprintf("%d", poCnt), val.StringFixed(2), fmt.Sprintf("%d", grnCnt)})
		}

	case "transfers":
		rep.Title = "Multi-Branch Stock Transfers Report"
		trWhere := "st.organization_id = $1"
		args := []any{auth.OrganizationID}
		idx := 2
		if !auth.AllBranchesAccess {
			trWhere += fmt.Sprintf(" AND (st.source_branch_id = ANY($%d) OR st.destination_branch_id = ANY($%d))", idx, idx)
			args = append(args, auth.AllowedBranchIDs)
			idx++
		}
		if f.BranchID != nil {
			trWhere += fmt.Sprintf(" AND (st.source_branch_id = $%d OR st.destination_branch_id = $%d)", idx, idx)
			args = append(args, *f.BranchID)
		}
		rep.Headers = []string{"Transfer #", "Source Branch", "Dest Branch", "Status", "Dispatch Ref", "Created At"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT st.transfer_number, sb.name, db.name, st.status, st.dispatch_reference, to_char(st.created_at, 'YYYY-MM-DD')
			FROM stock_transfers st
			JOIN branches sb ON sb.id = st.source_branch_id
			JOIN branches db ON db.id = st.destination_branch_id
			WHERE %s
			ORDER BY st.created_at DESC
		`, trWhere), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var tno, sb, dbn, st, ref, dt string
			if err := rows.Scan(&tno, &sb, &dbn, &st, &ref, &dt); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{tno, sb, dbn, st, ref, dt})
		}

	case "stock_adjustments":
		rep.Title = "Stock Adjustments Report"
		where, args, _ := buildBranchScope("sa", 2)
		rep.Headers = []string{"Adj #", "Branch", "SKU", "Product", "Type", "Quantity", "Total Cost", "Status", "Reason"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT sa.adjustment_number, br.name, p.sku, p.name, sa.adjustment_type, sa.quantity, sa.total_cost, sa.status, sa.reason
			FROM stock_adjustments sa
			JOIN branches br ON br.id = sa.branch_id
			JOIN products p ON p.id = sa.product_id
			WHERE %s
			ORDER BY sa.created_at DESC
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var ano, br, sku, pn, tp, st, rsn string
			var qty, tc decimal.Decimal
			if err := rows.Scan(&ano, &br, &sku, &pn, &tp, &qty, &tc, &st, &rsn); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{ano, br, sku, pn, tp, qty.StringFixed(2), tc.StringFixed(2), st, rsn})
		}

	case "reorder_recommendations":
		rep.Title = "Reorder Recommendations Report"
		where, args, _ := buildBranchScope("rs", 2)
		rep.Headers = []string{"Branch", "SKU", "Product", "Urgency", "Available", "Incoming", "In Transit", "Avg Daily", "Coverage (d)", "Suggested Qty", "Supplier"}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`
			SELECT br.name, p.sku, p.name, rs.urgency, rs.available_qty, rs.incoming_qty, rs.in_transit_qty,
				rs.avg_daily_demand, rs.stock_coverage_days, rs.suggested_qty, COALESCE(sup.business_name,'-')
			FROM reorder_suggestions rs
			JOIN branches br ON br.id = rs.branch_id
			JOIN products p ON p.id = rs.product_id
			LEFT JOIN suppliers sup ON sup.id = rs.preferred_supplier_id
			WHERE %s AND rs.status = 'OPEN'
			ORDER BY rs.urgency, rs.stock_coverage_days ASC
		`, where), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var br, sku, pn, urg, sup string
			var av, inc, tr, avg, cov, sug decimal.Decimal
			if err := rows.Scan(&br, &sku, &pn, &urg, &av, &inc, &tr, &avg, &cov, &sug, &sup); err != nil {
				return nil, err
			}
			rep.Rows = append(rep.Rows, []string{br, sku, pn, urg, av.StringFixed(2), inc.StringFixed(2), tr.StringFixed(2), avg.StringFixed(2), cov.StringFixed(1), sug.StringFixed(0), sup})
		}

	default:
		return nil, domain.NewValidationError("unsupported report_type: " + f.ReportType)
	}

	return rep, nil
}

func RenderReportCSV(rep *ReportTable) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(rep.Headers)
	for _, r := range rep.Rows {
		_ = w.Write(r)
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
