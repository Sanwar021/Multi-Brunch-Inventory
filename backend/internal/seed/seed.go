package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/atlas-inventory/backend/internal/config"
	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

func SyncPermissions(ctx context.Context, pool *pgxpool.Pool) error {
	for _, p := range domain.AllPermissions {
		if _, err := pool.Exec(ctx, `
			INSERT INTO permissions (code, resource, action, description)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (code) DO UPDATE SET resource = $2, action = $3, description = $4
		`, p.Code, p.Resource, p.Action, p.Description); err != nil {
			return fmt.Errorf("sync permission %s: %w", p.Code, err)
		}
	}
	return nil
}

func SeedDemoIfEmpty(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config, logger *slog.Logger) error {
	if err := SyncPermissions(ctx, pool); err != nil {
		return err
	}
	if !cfg.SeedDemoData {
		return nil
	}

	var orgCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM organizations`).Scan(&orgCount); err != nil {
		return err
	}
	if orgCount > 0 {
		return nil
	}

	logger.Info("seeding Bangladesh cigarette & tobacco demo organization, branches, catalog, suppliers, and ledger-consistent operations")

	var orgID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO organizations (name, legal_name, tax_id, base_currency, timezone, email, phone, address, settings)
		VALUES (
			'Bengal Leaf Tobacco & Cigarette Industries (Sample)',
			'Bengal Leaf Tobacco & Cigarette Industries PLC',
			'BD-BIN-000481927-0101',
			'BDT',
			'Asia/Dhaka',
			'supplychain@bengalleaf-demo.bd',
			'+880 2-9881240',
			'Plot 36, Kemal Ataturk Avenue, Banani, Dhaka-1213, Bangladesh',
			'{"near_expiry_days": 30, "default_demand_window_days": 30, "adjustment_approval_threshold": 25000, "allow_negative_stock": false}'::jsonb
		) RETURNING id
	`).Scan(&orgID); err != nil {
		return err
	}

	// Roles
	roleIDBySlug := make(map[string]uuid.UUID)
	for _, rt := range domain.DefaultRoleTemplates() {
		var rid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO roles (organization_id, slug, name, description, is_system)
			VALUES ($1, $2, $3, $4, TRUE) RETURNING id
		`, orgID, rt.Slug, rt.Name, rt.Description).Scan(&rid); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT $1, id FROM permissions WHERE code = ANY($2)
		`, rid, rt.Permissions); err != nil {
			return err
		}
		roleIDBySlug[rt.Slug] = rid
	}

	// 4 Bangladeshi Operational Branches & Primary Warehouses
	type brSeed struct {
		code, name, city, state, country, mgr, whCode, whName, whType string
	}
	brSeeds := []brSeed{
		{"DHK-HQ", "Dhaka Factory & Banani Hub (Sample)", "Dhaka", "Dhaka Division", "Bangladesh", "Kamrul Hasan", "DHK-FG", "Dhaka Finished Goods Vault", "MAIN"},
		{"CTG-HUB", "Chattogram Port & Regional Depot (Sample)", "Chattogram", "Chattogram Division", "Bangladesh", "Tanvir Ahmed", "CTG-MAIN", "Chattogram Distribution Center", "MAIN"},
		{"KUS-PLT", "Kushtia Leaf Processing Plant (Sample)", "Kushtia", "Khulna Division", "Bangladesh", "Mahmudul Haque", "KUS-LEAF", "Kushtia Green Leaf Curing Store", "MAIN"},
		{"SYL-DEP", "Sylhet North-East Depot (Sample)", "Sylhet", "Sylhet Division", "Bangladesh", "Ashraf Uddin", "SYL-MAIN", "Sylhet Regional Trade Depot", "GENERAL"},
	}

	branchIDs := make(map[string]uuid.UUID)
	whIDs := make(map[string]uuid.UUID)
	for _, bs := range brSeeds {
		var bid, wid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO branches (organization_id, code, name, city, state, country, manager_name, email, phone)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'+880 1711-004200') RETURNING id
		`, orgID, bs.code, bs.name, bs.city, bs.state, bs.country, bs.mgr, "branch."+bs.code+"@bengalleaf-demo.bd").Scan(&bid); err != nil {
			return err
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO warehouses (organization_id, branch_id, code, name, warehouse_type, is_default)
			VALUES ($1,$2,$3,$4,$5,TRUE) RETURNING id
		`, orgID, bid, bs.whCode, bs.whName, bs.whType).Scan(&wid); err != nil {
			return err
		}
		_, _ = pool.Exec(ctx, `UPDATE branches SET default_warehouse_id = $1 WHERE id = $2`, wid, bid)
		branchIDs[bs.code] = bid
		whIDs[bs.whCode] = wid
	}

	// Secondary Warehouses (Climate-Controlled Leaf Vault & Chattogram Trade Annex)
	var dhkLeafWH, ctgRetWH uuid.UUID
	_ = pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, branch_id, code, name, warehouse_type) VALUES ($1,$2,'DHK-LEAF','Dhaka Conditioned Tobacco Leaf Store','COLD_STORAGE') RETURNING id`, orgID, branchIDs["DHK-HQ"]).Scan(&dhkLeafWH)
	_ = pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, branch_id, code, name, warehouse_type) VALUES ($1,$2,'CTG-RET','Chattogram Wholesale Dispatch Annex','RETAIL') RETURNING id`, orgID, branchIDs["CTG-HUB"]).Scan(&ctgRetWH)
	whIDs["DHK-LEAF"] = dhkLeafWH
	whIDs["CTG-RET"] = ctgRetWH

	// Storage Locations / Bins
	_, _ = pool.Exec(ctx, `INSERT INTO storage_locations (organization_id, branch_id, warehouse_id, code, name, aisle, rack, bin, location_type) VALUES ($1,$2,$3,'FG-VAULT-A1','Finished Goods Vault Bay A1','A1','R1','B1','STORAGE')`, orgID, branchIDs["DHK-HQ"], whIDs["DHK-FG"])
	_, _ = pool.Exec(ctx, `INSERT INTO storage_locations (organization_id, branch_id, warehouse_id, code, name, aisle, rack, bin, location_type) VALUES ($1,$2,$3,'NBR-SEC-01','NBR Bandroll Security Cage','S1','R1','01','STORAGE')`, orgID, branchIDs["DHK-HQ"], whIDs["DHK-FG"])
	_, _ = pool.Exec(ctx, `INSERT INTO storage_locations (organization_id, branch_id, warehouse_id, code, name, aisle, rack, bin, location_type) VALUES ($1,$2,$3,'LEAF-HUM-C1','Conditioned Leaf Rack C1','C1','R2','B1','STORAGE')`, orgID, branchIDs["DHK-HQ"], dhkLeafWH)
	_, _ = pool.Exec(ctx, `INSERT INTO storage_locations (organization_id, branch_id, warehouse_id, code, name, aisle, rack, bin, location_type) VALUES ($1,$2,$3,'CTG-RCV-D1','Chattogram Receiving Bay D1','D1','R0','01','RECEIVING')`, orgID, branchIDs["CTG-HUB"], whIDs["CTG-MAIN"])

	// 7 Demo Users across all roles
	demoPass, err := bcrypt.GenerateFromPassword([]byte("AtlasDemo@2026"), 10)
	if err != nil {
		return err
	}
	type userSeed struct {
		email, name, title, roleSlug string
		allBranches                  bool
		branchCodes                  []string
	}
	userSeeds := []userSeed{
		{"superadmin@atlas-demo.io", "Rafiqul Islam", "Director of Supply Chain", "super_admin", true, nil},
		{"admin@atlas-demo.io", "Nusrat Jahan", "Head of Operations & Admin", "org_admin", true, nil},
		{"procurement@atlas-demo.io", "Tariq Mahmud", "Head of Leaf & Procurement", "procurement_manager", true, nil},
		{"branch.dhk@atlas-demo.io", "Kamrul Hasan", "Dhaka Plant & Hub Manager", "branch_manager", false, []string{"DHK-HQ"}},
		{"inventory@atlas-demo.io", "Farhana Yasmin", "Regional Inventory Controller", "inventory_manager", false, []string{"DHK-HQ", "CTG-HUB"}},
		{"staff.ctg@atlas-demo.io", "Tanvir Ahmed", "Chattogram Depot Officer", "inventory_staff", false, []string{"CTG-HUB"}},
		{"auditor@atlas-demo.io", "Sadia Rahman", "Excise & Compliance Auditor", "auditor", true, nil},
	}

	var superAdminID uuid.UUID
	for _, us := range userSeeds {
		var uid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (organization_id, email, password_hash, full_name, job_title, all_branches_access, is_active)
			VALUES ($1,$2,$3,$4,$5,$6,TRUE) RETURNING id
		`, orgID, us.email, string(demoPass), us.name, us.title, us.allBranches).Scan(&uid); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, uid, roleIDBySlug[us.roleSlug]); err != nil {
			return err
		}
		for _, bc := range us.branchCodes {
			_, _ = pool.Exec(ctx, `INSERT INTO user_branch_access (user_id, branch_id) VALUES ($1, $2)`, uid, branchIDs[bc])
		}
		if us.roleSlug == "super_admin" {
			superAdminID = uid
		}
	}

	// Units & Bangladesh Cigarette Packaging Conversions
	unitIDs := make(map[string]uuid.UUID)
	for _, u := range []struct{ code, name string }{
		{"PACK", "20-Stick Pack"},
		{"OUTER", "10-Pack Carton (Outer)"},
		{"CASE", "Master Case (50 Outers)"},
		{"KG", "Kilogram"},
		{"LTR", "Liter"},
		{"ROLL", "Industrial Bobbin / Roll"},
	} {
		var uid uuid.UUID
		_ = pool.QueryRow(ctx, `INSERT INTO product_units (organization_id, code, name, precision_digits) VALUES ($1,$2,$3,4) RETURNING id`, orgID, u.code, u.name).Scan(&uid)
		unitIDs[u.code] = uid
	}
	_, _ = pool.Exec(ctx, `INSERT INTO unit_conversions (organization_id, from_unit_id, to_unit_id, conversion_factor) VALUES ($1,$2,$3,10)`, orgID, unitIDs["OUTER"], unitIDs["PACK"])
	_, _ = pool.Exec(ctx, `INSERT INTO unit_conversions (organization_id, from_unit_id, to_unit_id, conversion_factor) VALUES ($1,$2,$3,500)`, orgID, unitIDs["CASE"], unitIDs["PACK"])

	// 6 Tobacco & Cigarette Categories
	catIDs := make(map[string]uuid.UUID)
	for _, c := range []struct{ code, name string }{
		{"FG-LUX", "Premium & King Size Cigarettes"},
		{"FG-VAL", "Popular & Value Cigarettes"},
		{"LEAF", "Raw Tobacco Leaf & Cut Rag"},
		{"FLAV", "Flavors, Capsules & Humectants"},
		{"FILTER", "Filter Tow & Cigarette Papers"},
		{"PACK", "Pack Blanks, Foil & NBR Bandrolls"},
	} {
		var cid uuid.UUID
		_ = pool.QueryRow(ctx, `INSERT INTO product_categories (organization_id, code, name) VALUES ($1,$2,$3) RETURNING id`, orgID, c.code, c.name).Scan(&cid)
		catIDs[c.code] = cid
	}

	// 34 Authentic Bangladesh Cigarette Brands, Tobacco Leaves, Filters, Flavors & Packaging SKUs (BDT pricing)
	type prodSeed struct {
		sku, barcode, name, cat, brand, unit string
		cost, price, min, rop, max, safety   float64
		lead                                 int
		batch, expiry                        bool
	}
	prodSeeds := []prodSeed{
		// Premium & King Size Cigarettes (BDT per 20-stick pack)
		{"BD-CIG-1001", "880901100101", "Benson & Hedges Special Filter 20s", "FG-LUX", "Benson & Hedges", "PACK", 365.00, 410.00, 120, 260, 1000, 90, 5, true, true},
		{"BD-CIG-1002", "880901100102", "Benson & Hedges Blue Gold 20s", "FG-LUX", "Benson & Hedges", "PACK", 365.00, 410.00, 100, 220, 850, 80, 5, true, true},
		{"BD-CIG-1003", "880901100103", "Benson & Hedges Switch Capsule 20s", "FG-LUX", "Benson & Hedges", "PACK", 375.00, 420.00, 100, 240, 900, 80, 5, true, true},
		{"BD-CIG-1004", "880901100104", "John Player Gold Leaf King Size 20s", "FG-LUX", "Gold Leaf", "PACK", 285.00, 325.00, 250, 500, 2000, 180, 4, true, true},
		{"BD-CIG-1005", "880901100105", "John Player Gold Leaf Switch 20s", "FG-LUX", "Gold Leaf", "PACK", 295.00, 335.00, 180, 380, 1400, 130, 4, true, true},
		{"BD-CIG-1006", "880901100106", "Marlboro Gold Original 20s", "FG-LUX", "Marlboro", "PACK", 370.00, 415.00, 90, 200, 750, 70, 6, true, true},
		{"BD-CIG-1007", "880901100107", "Marlboro Red Filter 20s", "FG-LUX", "Marlboro", "PACK", 370.00, 415.00, 80, 180, 700, 60, 6, true, true},
		{"BD-CIG-1008", "880901100108", "Dunhill Switch King Size 20s", "FG-LUX", "Dunhill", "PACK", 380.00, 425.00, 60, 140, 550, 50, 7, true, true},
		{"BD-CIG-1009", "880901100109", "Camel Yellow Filter 20s", "FG-LUX", "Camel", "PACK", 320.00, 360.00, 70, 150, 600, 55, 6, true, true},

		// Popular & Value Segment Cigarettes (BDT per 20-stick pack)
		{"BD-CIG-2001", "880901200201", "Star King Size Filter 20s", "FG-VAL", "Star", "PACK", 182.00, 210.00, 300, 650, 2600, 240, 3, true, true},
		{"BD-CIG-2002", "880901200202", "Star Next Filter 20s", "FG-VAL", "Star", "PACK", 185.00, 212.00, 220, 480, 1900, 170, 3, true, true},
		{"BD-CIG-2003", "880901200203", "Navy Classic Filter 20s", "FG-VAL", "Navy", "PACK", 178.00, 205.00, 250, 550, 2200, 200, 3, true, true},
		{"BD-CIG-2004", "880901200204", "Royals Gold Filter 20s", "FG-VAL", "Royals", "PACK", 150.00, 175.00, 240, 520, 2100, 190, 4, true, true},
		{"BD-CIG-2005", "880901200205", "Royals Next Blue 20s", "FG-VAL", "Royals", "PACK", 152.00, 178.00, 200, 440, 1800, 160, 4, true, true},
		{"BD-CIG-2006", "880901200206", "Derby Filter 20s", "FG-VAL", "Derby", "PACK", 128.00, 150.00, 400, 900, 3600, 350, 3, true, true},
		{"BD-CIG-2007", "880901200207", "Derby Style Slim 20s", "FG-VAL", "Derby", "PACK", 132.00, 154.00, 280, 600, 2400, 220, 3, true, true},
		{"BD-CIG-2008", "880901200208", "Hollywood Red Filter 20s", "FG-VAL", "Hollywood", "PACK", 126.00, 148.00, 350, 750, 3000, 280, 3, true, true},
		{"BD-CIG-2009", "880901200209", "Pilot King Filter 20s", "FG-VAL", "Pilot", "PACK", 125.00, 146.00, 350, 760, 3000, 280, 3, true, true},
		{"BD-CIG-2010", "880901200210", "Sheikh Special Filter 20s", "FG-VAL", "Sheikh", "PACK", 124.00, 145.00, 300, 680, 2800, 250, 3, true, true},
		{"BD-CIG-2011", "880901200211", "Marise Filter 20s", "FG-VAL", "Marise", "PACK", 124.00, 145.00, 250, 560, 2200, 200, 4, true, true},

		// Raw Tobacco Leaf & Blends (KG)
		{"BD-LF-3001", "880901300301", "Kushtia Flue-Cured Virginia (FCV) Grade A1", "LEAF", "Bengal Leaf", "KG", 415.00, 0.00, 400, 900, 3500, 300, 10, true, true},
		{"BD-LF-3002", "880901300302", "Rangpur Flue-Cured Virginia (FCV) Grade B1", "LEAF", "Bengal Leaf", "KG", 345.00, 0.00, 350, 800, 3200, 280, 10, true, true},
		{"BD-LF-3003", "880901300303", "Bandarban Air-Cured Burley Leaf", "LEAF", "Chittagong Hill", "KG", 390.00, 0.00, 200, 450, 1800, 160, 12, true, true},
		{"BD-LF-3004", "880901300304", "Oriental Aromatic Sun-Cured Leaf Blend", "LEAF", "Bengal Leaf", "KG", 690.00, 0.00, 100, 220, 900, 80, 14, true, true},
		{"BD-LF-3005", "880901300305", "Processed King-Size Cut Rag Blend", "LEAF", "Bengal Leaf", "KG", 540.00, 0.00, 250, 600, 2400, 200, 7, true, true},

		// Flavors, Menthol Capsules & Humectants
		{"BD-FL-4001", "880901400401", "Menthol Burst Crush-Capsule Essence", "FLAV", "Bengal Aromatics", "LTR", 3200.00, 0.00, 20, 45, 160, 15, 10, true, true},
		{"BD-FL-4002", "880901400402", "Propylene Glycol Humectant (PG-USP)", "FLAV", "Bengal Aromatics", "LTR", 480.00, 0.00, 60, 140, 550, 50, 8, true, true},
		{"BD-FL-4003", "880901400403", "Virginia Casing Cocoa-Licorice Extract", "FLAV", "Bengal Aromatics", "LTR", 1450.00, 0.00, 25, 60, 220, 20, 9, true, true},

		// Filter Tow & Cigarette Papers
		{"BD-FT-5001", "880901500501", "Cellulose Acetate Filter Tow (3.0Y/35000)", "FILTER", "Padma Tow", "KG", 680.00, 0.00, 120, 280, 1100, 100, 10, true, false},
		{"BD-FT-5002", "880901500502", "Cigarette Paper Bobbin 27mm x 6000m", "FILTER", "Padma Paper", "ROLL", 1650.00, 0.00, 40, 95, 360, 35, 7, true, false},
		{"BD-FT-5003", "880901500503", "Cork Perforated Tipping Paper 38mm", "FILTER", "Padma Paper", "ROLL", 1420.00, 0.00, 40, 90, 340, 30, 7, true, false},

		// Packaging, Foil & NBR Revenue Bandrolls
		{"BD-PK-6001", "880901600601", "Hinge-Lid Printed Pack Blank (Gold 20s)", "PACK", "Meghna Pack", "PACK", 6.20, 0.00, 2000, 5000, 20000, 1500, 6, false, false},
		{"BD-PK-6002", "880901600602", "Inner Embossed Aluminium Foil Roll", "PACK", "Meghna Pack", "ROLL", 2450.00, 0.00, 30, 70, 260, 25, 6, false, false},
		{"BD-PK-6003", "880901600603", "NBR Excise Tax Bandroll Stamp Roll (10k)", "PACK", "NBR Security", "ROLL", 4500.00, 0.00, 25, 60, 220, 20, 7, true, false},
	}

	prodIDs := make(map[string]uuid.UUID)
	for _, ps := range prodSeeds {
		var pid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO products (
				organization_id, category_id, base_unit_id, sku, barcode, name, brand,
				purchase_price, selling_price, tax_rate, min_stock_level, reorder_point, max_stock_level, safety_stock,
				lead_time_days, track_batch, track_expiry, is_active
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,15.00,$10,$11,$12,$13,$14,$15,$16,TRUE)
			RETURNING id
		`, orgID, catIDs[ps.cat], unitIDs[ps.unit], ps.sku, ps.barcode, ps.name, ps.brand,
			ps.cost, ps.price, ps.min, ps.rop, ps.max, ps.safety, ps.lead, ps.batch, ps.expiry).Scan(&pid); err != nil {
			return err
		}
		prodIDs[ps.sku] = pid
	}

	// 6 Bangladeshi Tobacco Industry Suppliers
	supSeeds := []struct {
		code, name, contact, email, city, terms string
		lead                                     int
	}{
		{"SUP-KUS", "Kushtia Green Leaf Growers Co-op (Sample)", "Md. Anisur Rahman", "supply@kushtialeaf-sample.bd", "Kushtia", "NET_30", 8},
		{"SUP-RGP", "Rangpur Agro-Tobacco Traders Ltd. (Sample)", "Shahidul Islam", "desk@rangpurtobacco-sample.bd", "Rangpur", "NET_30", 9},
		{"SUP-MGN", "Meghna Precision Packaging & Foil Ltd. (Sample)", "Rezaul Karim", "orders@meghnapack-sample.bd", "Narayanganj", "NET_15", 5},
		{"SUP-PAD", "Padma Filter Tow & Paper Mills (Sample)", "Faisal Chowdhury", "sales@padmatow-sample.bd", "Gazipur", "NET_30", 7},
		{"SUP-BGM", "Bengal Aromatics & Humectant Corp. (Sample)", "Nadia Sultana", "trade@bengalaroma-sample.bd", "Dhaka", "NET_30", 9},
		{"SUP-NBR", "Security Printing & NBR Bandroll Depot (Sample)", "Golam Kibria", "dispatch@nbrsecurity-sample.bd", "Gazipur", "PREPAID", 6},
	}
	supIDs := make(map[string]uuid.UUID)
	for _, ss := range supSeeds {
		var sid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO suppliers (organization_id, supplier_code, business_name, contact_person, email, phone, city, country, payment_terms, lead_time_days, status)
			VALUES ($1,$2,$3,$4,$5,'+880 1713-550199',$6,'Bangladesh',$7,$8,'ACTIVE') RETURNING id
		`, orgID, ss.code, ss.name, ss.contact, ss.email, ss.city, ss.terms, ss.lead).Scan(&sid); err != nil {
			return err
		}
		supIDs[ss.code] = sid
	}

	catToSup := map[string]string{
		"FG-LUX": "SUP-MGN",
		"FG-VAL": "SUP-MGN",
		"LEAF":   "SUP-KUS",
		"FLAV":   "SUP-BGM",
		"FILTER": "SUP-PAD",
		"PACK":   "SUP-NBR",
	}
	for _, ps := range prodSeeds {
		supCode := catToSup[ps.cat]
		if ps.sku == "BD-LF-3002" {
			supCode = "SUP-RGP"
		} else if ps.sku == "BD-PK-6001" || ps.sku == "BD-PK-6002" {
			supCode = "SUP-MGN"
		}
		_, _ = pool.Exec(ctx, `
			INSERT INTO supplier_products (organization_id, supplier_id, product_id, supplier_sku, unit_cost, min_order_qty, lead_time_days, is_preferred)
			VALUES ($1,$2,$3,$4,$5,10,$6,TRUE)
		`, orgID, supIDs[supCode], prodIDs[ps.sku], "VND-"+ps.sku, ps.cost, ps.lead)
	}

	// Execute real service operations so stock_ledger & inventory_balances reconcile 100%
	engine := service.NewInventoryEngine(pool)
	poSvc := service.NewPurchaseOrderService(pool, engine)
	grnSvc := service.NewGRNService(pool, engine)
	trSvc := service.NewTransferService(pool, engine)
	adjSvc := service.NewAdjustmentCountService(pool, engine)
	reorderSvc := service.NewReorderService(pool, poSvc)

	allBrIDs := []uuid.UUID{branchIDs["DHK-HQ"], branchIDs["CTG-HUB"], branchIDs["KUS-PLT"], branchIDs["SYL-DEP"]}
	brMap := map[uuid.UUID]bool{}
	for _, b := range allBrIDs {
		brMap[b] = true
	}
	adminAuth := &domain.AuthContext{
		UserID:            superAdminID,
		OrganizationID:    orgID,
		Email:             "superadmin@atlas-demo.io",
		FullName:          "Rafiqul Islam",
		AllBranchesAccess: true,
		AllowedBranchIDs:  allBrIDs,
		AllowedBranchMap:  brMap,
		Permissions:       map[string]bool{domain.PermInventoryApproveAdj: true},
	}

	today := time.Now().UTC()
	mfgStr := today.AddDate(0, -2, 0).Format("2006-01-02")
	expNear := today.AddDate(0, 0, 14).Format("2006-01-02")
	expSoon := today.AddDate(0, 0, 22).Format("2006-01-02")
	expMid := today.AddDate(0, 3, 0).Format("2006-01-02")
	expFar := today.AddDate(1, 0, 0).Format("2006-01-02")

	seedPOAndReceive := func(supCode, brCode, whCode string, expDeliv string, items []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}, receive bool) (*domain.PurchaseOrder, error) {
		var poItems []service.PurchaseOrderItemInput
		for _, it := range items {
			poItems = append(poItems, service.PurchaseOrderItemInput{
				ProductID:  prodIDs[it.sku],
				OrderedQty: decimal.NewFromFloat(it.qty),
				UnitCost:   decimal.NewFromFloat(it.cost),
			})
		}
		po, err := poSvc.CreatePurchaseOrder(ctx, adminAuth, service.PurchaseOrderRequest{
			SupplierID:           supIDs[supCode],
			BranchID:             branchIDs[brCode],
			WarehouseID:          whIDs[whCode],
			ExpectedDeliveryDate: &expDeliv,
			Notes:                "Scheduled procurement batch (Sample Data)",
			Items:                poItems,
		})
		if err != nil {
			return nil, err
		}
		if _, err := poSvc.SubmitPurchaseOrder(ctx, adminAuth, po.ID); err != nil {
			return nil, err
		}
		po, err = poSvc.ApprovePurchaseOrder(ctx, adminAuth, po.ID)
		if err != nil {
			return nil, err
		}
		if receive {
			poItemByProd := make(map[uuid.UUID]uuid.UUID, len(po.Items))
			for _, pi := range po.Items {
				poItemByProd[pi.ProductID] = pi.ID
			}
			var grnItems []service.GRNItemInput
			for _, it := range items {
				var expPtr, mfgPtr *string
				if it.exp != "" {
					e := it.exp
					expPtr = &e
					m := mfgStr
					mfgPtr = &m
				}
				grnItems = append(grnItems, service.GRNItemInput{
					POItemID:          poItemByProd[prodIDs[it.sku]],
					BatchNumber:       it.batch,
					ManufacturingDate: mfgPtr,
					ExpiryDate:        expPtr,
					AcceptedQty:       decimal.NewFromFloat(it.rec),
					RejectedQty:       decimal.NewFromFloat(it.rej),
					UnitCost:          decimal.NewFromFloat(it.cost),
					RejectionReason:   "Moisture contamination during lorry transit",
				})
			}
			grn, err := grnSvc.CreateGRN(ctx, adminAuth, service.CreateGRNRequest{
				PurchaseOrderID:     po.ID,
				SupplierDeliveryRef: "CHALLAN-" + po.PONumber,
				InspectionNotes:     "Factory QC moisture & weight verified",
				Items:               grnItems,
			})
			if err != nil {
				return nil, err
			}
			if _, err := grnSvc.PostGRN(ctx, adminAuth, grn.ID, "seed-grn-"+grn.ID.String()); err != nil {
				return nil, err
			}
		}
		return poSvc.GetPurchaseOrder(ctx, adminAuth, po.ID)
	}

	// 1. Kushtia Leaf Procurement -> Kushtia Curing Store
	if _, err := seedPOAndReceive("SUP-KUS", "KUS-PLT", "KUS-LEAF", today.AddDate(0, 0, -4).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-LF-3001", "KUS-FCV-26A", expFar, 1800, 1760, 40, 415.00},
		{"BD-LF-3003", "BDN-BRL-26A", expMid, 950, 950, 0, 390.00},
		{"BD-LF-3004", "ORN-SUN-26A", expMid, 420, 420, 0, 690.00},
	}, true); err != nil {
		return err
	}

	// 2. Rangpur FCV & Dhaka Conditioned Leaf Store
	if _, err := seedPOAndReceive("SUP-RGP", "DHK-HQ", "DHK-LEAF", today.AddDate(0, 0, -2).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-LF-3002", "RGP-FCV-26B", expFar, 1500, 1500, 0, 345.00},
		{"BD-LF-3005", "CUT-RAG-26C", expNear, 880, 880, 0, 540.00},
	}, true); err != nil {
		return err
	}

	// 3. Padma Filters, Flavors & NBR Security Packaging -> Dhaka Factory
	if _, err := seedPOAndReceive("SUP-PAD", "DHK-HQ", "DHK-FG", today.AddDate(0, 0, -3).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-FT-5001", "TOW-PAD-901", "", 650, 650, 0, 680.00},
		{"BD-FT-5002", "BOB-27M-902", "", 190, 190, 0, 1650.00},
		{"BD-FT-5003", "TIP-38M-903", "", 180, 180, 0, 1420.00},
	}, true); err != nil {
		return err
	}

	if _, err := seedPOAndReceive("SUP-BGM", "DHK-HQ", "DHK-LEAF", today.AddDate(0, 0, -2).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-FL-4001", "MNT-CAP-411", expMid, 95, 95, 0, 3200.00},
		{"BD-FL-4002", "PGU-HUM-412", expFar, 260, 260, 0, 480.00},
		{"BD-FL-4003", "CAS-EXT-413", expSoon, 110, 110, 0, 1450.00},
	}, true); err != nil {
		return err
	}

	// Partially Received NBR Bandroll & Meghna Packaging PO
	if _, err := seedPOAndReceive("SUP-NBR", "DHK-HQ", "DHK-FG", today.AddDate(0, 0, 2).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-PK-6003", "NBR-TAX-26X", "", 120, 75, 0, 4500.00},
		{"BD-PK-6001", "", "", 12000, 9500, 0, 6.20},
		{"BD-PK-6002", "", "", 140, 140, 0, 2450.00},
	}, true); err != nil {
		return err
	}

	// 4. Finished Cigarette Production Lots -> Dhaka Finished Goods Vault (DHK-FG)
	if _, err := seedPOAndReceive("SUP-MGN", "DHK-HQ", "DHK-FG", today.AddDate(0, 0, -1).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-CIG-1001", "DHK-BH-2611A", expFar, 800, 800, 0, 365.00},
		{"BD-CIG-1002", "DHK-BHG-2611B", expMid, 620, 620, 0, 365.00},
		{"BD-CIG-1003", "DHK-BHS-2611C", expNear, 540, 540, 0, 375.00},
		{"BD-CIG-1004", "DHK-GL-2611D", expFar, 1600, 1600, 0, 285.00},
		{"BD-CIG-1005", "DHK-GLS-2611E", expMid, 920, 920, 0, 295.00},
		{"BD-CIG-1006", "DHK-MRG-2611F", expFar, 480, 480, 0, 370.00},
		{"BD-CIG-1007", "DHK-MRR-2611G", expMid, 410, 410, 0, 370.00},
		{"BD-CIG-1008", "DHK-DNH-2611H", expFar, 340, 340, 0, 380.00},
		{"BD-CIG-1009", "DHK-CML-2611J", expMid, 380, 380, 0, 320.00},
	}, true); err != nil {
		return err
	}

	// 5. Chattogram Regional Depot Finished Cigarettes (CTG-MAIN)
	if _, err := seedPOAndReceive("SUP-MGN", "CTG-HUB", "CTG-MAIN", today.AddDate(0, 0, -1).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-CIG-2001", "CTG-STR-2611A", expFar, 1850, 1850, 0, 182.00},
		{"BD-CIG-2002", "CTG-STN-2611B", expMid, 1200, 1200, 0, 185.00},
		{"BD-CIG-2003", "CTG-NVY-2611C", expFar, 1400, 1400, 0, 178.00},
		{"BD-CIG-2004", "CTG-RYG-2611D", expMid, 1300, 1300, 0, 150.00},
		{"BD-CIG-2005", "CTG-RYB-2611E", expSoon, 980, 980, 0, 152.00},
		{"BD-CIG-2006", "CTG-DRB-2611F", expFar, 2400, 2400, 0, 128.00},
	}, true); err != nil {
		return err
	}

	// 6. Sylhet Regional Depot Popular & Value Cigarettes (SYL-MAIN)
	if _, err := seedPOAndReceive("SUP-MGN", "SYL-DEP", "SYL-MAIN", today.AddDate(0, 0, -1).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-CIG-2007", "SYL-DRS-2611A", expFar, 1100, 1100, 0, 132.00},
		{"BD-CIG-2008", "SYL-HLW-2611B", expMid, 1450, 1450, 0, 126.00},
		{"BD-CIG-2009", "SYL-PLT-2611C", expFar, 1500, 1500, 0, 125.00},
		{"BD-CIG-2010", "SYL-SHK-2611D", expNear, 920, 920, 0, 124.00},
		{"BD-CIG-2011", "SYL-MRS-2611E", expMid, 880, 880, 0, 124.00},
	}, true); err != nil {
		return err
	}

	// Overdue Open PO for Chattogram Packaging/Filter Replenishment
	if _, err := seedPOAndReceive("SUP-PAD", "CTG-HUB", "CTG-MAIN", today.AddDate(0, 0, -2).Format("2006-01-02"), []struct {
		sku, batch, exp string
		qty, rec, rej   float64
		cost            float64
	}{
		{"BD-FT-5001", "", "", 320, 0, 0, 680.00},
		{"BD-FT-5002", "", "", 60, 0, 0, 1650.00},
	}, false); err != nil {
		return err
	}

	// Expired Tobacco Cut-Rag Legacy Lot (for Expiry Blocking & Alert Verification)
	var expBatchID uuid.UUID
	expPast := today.AddDate(0, 0, -8).Format("2006-01-02")
	_ = pool.QueryRow(ctx, `
		INSERT INTO inventory_batches (organization_id, branch_id, warehouse_id, product_id, supplier_id, batch_number, manufacturing_date, expiry_date, initial_qty, unit_cost, status)
		VALUES ($1,$2,$3,$4,$5,'KUS-EXP-25Z',$6,$7,95,540.00,'EXPIRED') RETURNING id
	`, orgID, branchIDs["DHK-HQ"], dhkLeafWH, prodIDs["BD-LF-3005"], supIDs["SUP-KUS"], today.AddDate(-1, 0, 0).Format("2006-01-02"), expPast).Scan(&expBatchID)
	_ = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := engine.ApplyLedgerMutationTx(ctx, tx, service.LedgerMutation{
			Key: service.BalanceKey{
				OrganizationID: orgID, BranchID: branchIDs["DHK-HQ"], WarehouseID: dhkLeafWH,
				ProductID: prodIDs["BD-LF-3005"], BatchID: &expBatchID,
			},
			TransactionType: "PURCHASE_RECEIPT", BalanceBucket: "ON_HAND", Delta: decimal.NewFromInt(95),
			UnitCost: decimal.NewFromFloat(540.00), ReferenceType: "OPENING_BALANCE", ReferenceNumber: "OB-LEAF-EXP",
			Reason: "Expired cut-rag reserve quarantined from blending", CreatedBy: superAdminID, AllowBlockedBatch: true,
		})
		return err
	})

	// Trade Dispatches & Factory Consumption (creates demand velocity & triggers low-stock alerts!)
	issueData := []struct {
		br, wh, sku, ref string
		qty              float64
	}{
		{"DHK-HQ", "DHK-FG", "BD-CIG-1003", "INV-DHK-4401", 390},
		{"DHK-HQ", "DHK-FG", "BD-CIG-1004", "INV-DHK-4402", 620},
		{"DHK-HQ", "DHK-LEAF", "BD-LF-3005", "BLD-DHK-901", 490},
		{"CTG-HUB", "CTG-MAIN", "BD-CIG-2006", "INV-CTG-3101", 1680},
		{"CTG-HUB", "CTG-MAIN", "BD-CIG-2001", "INV-CTG-3102", 1250},
		{"SYL-DEP", "SYL-MAIN", "BD-CIG-2010", "INV-SYL-2201", 460},
		{"KUS-PLT", "KUS-LEAF", "BD-LF-3003", "TRN-KUS-118", 590},
	}
	for _, isd := range issueData {
		if _, err := engine.IssueStock(ctx, adminAuth, service.IssueStockRequest{
			BranchID: branchIDs[isd.br], WarehouseID: whIDs[isd.wh], ProductID: prodIDs[isd.sku],
			Quantity: decimal.NewFromFloat(isd.qty), ReferenceNumber: isd.ref, Reason: "Distributor trade dispatch / production issue",
		}, ""); err != nil {
			return err
		}
	}

	// Distributor Allocation Reservation in Dhaka & Chattogram
	if _, err := engine.CreateReservation(ctx, adminAuth, service.CreateReservationRequest{
		BranchID: branchIDs["DHK-HQ"], WarehouseID: whIDs["DHK-FG"], ProductID: prodIDs["BD-CIG-1001"],
		Quantity: decimal.NewFromInt(120), ReferenceType: "SALES_ORDER", ReferenceNumber: "DIST-DHK-771", Notes: "Gulshan & Banani modern trade allocation",
	}, "seed-res-dhk"); err != nil {
		return err
	}

	// Inter-Branch Transfers:
	// (1) Dispatched In-Transit: Dhaka Vault -> Chattogram Distribution (Gold Leaf 20s)
	var glBatchID uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM inventory_batches WHERE organization_id=$1 AND batch_number='DHK-GL-2611D' LIMIT 1`, orgID).Scan(&glBatchID)
	tr1, err := trSvc.CreateTransfer(ctx, adminAuth, service.CreateTransferRequest{
		SourceBranchID: branchIDs["DHK-HQ"], SourceWarehouseID: whIDs["DHK-FG"],
		DestinationBranchID: branchIDs["CTG-HUB"], DestinationWarehouseID: whIDs["CTG-MAIN"],
		Notes: "Chattogram port distributor weekly Gold Leaf replenishment",
		Items: []service.TransferItemInput{
			{ProductID: prodIDs["BD-CIG-1004"], SourceBatchID: &glBatchID, RequestedQty: decimal.NewFromInt(300)},
		},
	})
	if err != nil {
		return err
	}
	_, _ = trSvc.TransitionTransfer(ctx, adminAuth, tr1.ID, "SUBMIT", "")
	_, _ = trSvc.TransitionTransfer(ctx, adminAuth, tr1.ID, "APPROVE", "")
	if _, err := trSvc.DispatchTransfer(ctx, adminAuth, tr1.ID, service.DispatchTransferRequest{DispatchReference: "CHALLAN-DHK-CTG-882"}, "seed-tr1-disp"); err != nil {
		return err
	}

	// (2) Fully Received Transfer: Kushtia Curing Store -> Dhaka Conditioned Leaf Store (Kushtia FCV Grade A1)
	var kusBatchID uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM inventory_batches WHERE organization_id=$1 AND batch_number='KUS-FCV-26A' LIMIT 1`, orgID).Scan(&kusBatchID)
	tr2, err := trSvc.CreateTransfer(ctx, adminAuth, service.CreateTransferRequest{
		SourceBranchID: branchIDs["KUS-PLT"], SourceWarehouseID: whIDs["KUS-LEAF"],
		DestinationBranchID: branchIDs["DHK-HQ"], DestinationWarehouseID: dhkLeafWH,
		Notes: "Primary cured FCV leaf dispatch to Dhaka blending floor",
		Items: []service.TransferItemInput{
			{ProductID: prodIDs["BD-LF-3001"], SourceBatchID: &kusBatchID, RequestedQty: decimal.NewFromInt(650)},
		},
	})
	if err != nil {
		return err
	}
	_, _ = trSvc.TransitionTransfer(ctx, adminAuth, tr2.ID, "SUBMIT", "")
	_, _ = trSvc.TransitionTransfer(ctx, adminAuth, tr2.ID, "APPROVE", "")
	tr2, _ = trSvc.DispatchTransfer(ctx, adminAuth, tr2.ID, service.DispatchTransferRequest{DispatchReference: "TRK-KUS-DHK-109"}, "seed-tr2-disp")
	_, _ = trSvc.ReceiveTransfer(ctx, adminAuth, tr2.ID, service.ReceiveTransferRequest{
		Items: []service.ReceiveTransferItemInput{{TransferItemID: tr2.Items[0].ID, AcceptedQty: decimal.NewFromInt(650)}},
	}, "seed-tr2-recv")

	// Stock Adjustment (Posted)
	adj, err := adjSvc.CreateAdjustment(ctx, adminAuth, service.CreateAdjustmentRequest{
		BranchID: branchIDs["DHK-HQ"], WarehouseID: whIDs["DHK-FG"], ProductID: prodIDs["BD-PK-6001"],
		AdjustmentType: "DAMAGE", Reason: "Pack blank carton scuffing on Line-3 feeder",
		Quantity: decimal.NewFromInt(120), SubmitImmediately: true,
	})
	if err == nil {
		_, _ = adjSvc.ApproveOrRejectAdjustment(ctx, adminAuth, adj.ID, true, "")
		_, _ = adjSvc.PostAdjustment(ctx, adminAuth, adj.ID, "seed-adj-bd1")
	}

	// Physical Stock Count (Submitted ready for review/posting)
	cnt, err := adjSvc.CreateCountSession(ctx, adminAuth, service.CreateCountSessionRequest{
		BranchID: branchIDs["DHK-HQ"], WarehouseID: whIDs["DHK-FG"], CountType: "CYCLE",
		ProductIDs: []uuid.UUID{prodIDs["BD-CIG-1001"], prodIDs["BD-PK-6003"]},
		Notes:      "Daily NBR bandroll & premium vault reconciliation count",
	})
	if err == nil && len(cnt.Items) > 0 {
		var recReq service.RecordCountItemsRequest
		for _, it := range cnt.Items {
			recReq.Items = append(recReq.Items, struct {
				CountItemID uuid.UUID       `json:"count_item_id" validate:"required"`
				CountedQty  decimal.Decimal `json:"counted_qty"`
				Notes       string          `json:"notes"`
			}{CountItemID: it.ID, CountedQty: it.SystemQtyAtStart, Notes: "Physical seal count matched"})
		}
		_, _ = adjSvc.RecordCounts(ctx, adminAuth, cnt.ID, recReq)
		_, _ = adjSvc.SubmitCountSession(ctx, adminAuth, cnt.ID)
	}

	// Generate Reorder Suggestions across all branches
	if _, err := reorderSvc.GenerateSuggestions(ctx, adminAuth, nil); err != nil {
		return err
	}

	logger.Info("Bangladesh cigarette & tobacco demo seed data completed successfully")
	return nil
}
