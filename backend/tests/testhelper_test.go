package tests

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/atlas-inventory/backend/internal/config"
	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/seed"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

type TestEnv struct {
	Pool       *pgxpool.Pool
	Cfg        *config.Config
	OrgID      uuid.UUID
	Branch1ID  uuid.UUID
	Branch2ID  uuid.UUID
	Wh1ID      uuid.UUID
	Wh2ID      uuid.UUID
	UnitPCS    uuid.UUID
	SupplierID uuid.UUID
	ProdStdID  uuid.UUID
	ProdExpID  uuid.UUID
	AdminAuth  *domain.AuthContext
	Br1Auth    *domain.AuthContext
	Staff1Auth *domain.AuthContext
	AuditorAuth *domain.AuthContext

	Engine     *service.InventoryEngine
	BatchSvc   *service.BatchService
	POSvc      *service.PurchaseOrderService
	GRNSvc     *service.GRNService
	TransferSvc *service.TransferService
	AdjCntSvc  *service.AdjustmentCountService
	ReorderSvc *service.ReorderService
}

func setupTestEnv(t *testing.T) *TestEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://atlas_user@127.0.0.1:55432/atlas_inventory_test?sslmode=disable"
	}

	pool, err := db.NewPool(ctx, dbURL, 25, 4)
	require.NoError(t, err, "connect to PostgreSQL test database")
	t.Cleanup(func() { pool.Close() })

	require.NoError(t, db.MigrateUp(ctx, pool))

	_, err = pool.Exec(ctx, `TRUNCATE organizations, permissions, document_sequences, idempotency_records CASCADE`)
	require.NoError(t, err)
	require.NoError(t, seed.SyncPermissions(ctx, pool))

	cfg := &config.Config{
		JWTAccessSecret:        "test-access-secret-32chars-minimum",
		JWTRefreshSecret:       "test-refresh-secret-32chars-minimum",
		AccessTokenTTL:         15 * time.Minute,
		RefreshTokenTTL:        24 * time.Hour,
		BcryptCost:             4,
		AuthRateLimitPerMinute: 1000,
	}

	env := &TestEnv{Pool: pool, Cfg: cfg}

	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO organizations (name, base_currency) VALUES ('Test Org', 'USD') RETURNING id`).Scan(&env.OrgID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO branches (organization_id, code, name) VALUES ($1,'B1','Branch One') RETURNING id`, env.OrgID).Scan(&env.Branch1ID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO branches (organization_id, code, name) VALUES ($1,'B2','Branch Two') RETURNING id`, env.OrgID).Scan(&env.Branch2ID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, branch_id, code, name, is_default) VALUES ($1,$2,'W1','Warehouse 1',TRUE) RETURNING id`, env.OrgID, env.Branch1ID).Scan(&env.Wh1ID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, branch_id, code, name, is_default) VALUES ($1,$2,'W2','Warehouse 2',TRUE) RETURNING id`, env.OrgID, env.Branch2ID).Scan(&env.Wh2ID))
	_, _ = pool.Exec(ctx, `UPDATE branches SET default_warehouse_id=$1 WHERE id=$2`, env.Wh1ID, env.Branch1ID)
	_, _ = pool.Exec(ctx, `UPDATE branches SET default_warehouse_id=$1 WHERE id=$2`, env.Wh2ID, env.Branch2ID)

	// Roles
	roleIDs := map[string]uuid.UUID{}
	for _, rt := range domain.DefaultRoleTemplates() {
		var rid uuid.UUID
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO roles (organization_id, slug, name, is_system) VALUES ($1,$2,$3,TRUE) RETURNING id`, env.OrgID, rt.Slug, rt.Name).Scan(&rid))
		_, err = pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1, id FROM permissions WHERE code = ANY($2)`, rid, rt.Permissions)
		require.NoError(t, err)
		roleIDs[rt.Slug] = rid
	}

	passHash, _ := bcrypt.GenerateFromPassword([]byte("TestPass@123"), 4)
	createUser := func(email, name, role string, allBr bool, brs []uuid.UUID) *domain.AuthContext {
		var uid uuid.UUID
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO users (organization_id, email, password_hash, full_name, all_branches_access, is_active)
			VALUES ($1,$2,$3,$4,$5,TRUE) RETURNING id
		`, env.OrgID, email, string(passHash), name, allBr).Scan(&uid))
		_, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1,$2)`, uid, roleIDs[role])
		require.NoError(t, err)
		for _, bid := range brs {
			_, err := pool.Exec(ctx, `INSERT INTO user_branch_access (user_id, branch_id) VALUES ($1,$2)`, uid, bid)
			require.NoError(t, err)
		}
		authCtx, err := middleware.LoadUserAuthContext(ctx, pool, uid)
		require.NoError(t, err)
		return authCtx
	}

	env.AdminAuth = createUser("admin@test.io", "Admin User", "super_admin", true, nil)
	env.Br1Auth = createUser("mgr1@test.io", "Branch1 Manager", "branch_manager", false, []uuid.UUID{env.Branch1ID})
	env.Staff1Auth = createUser("staff1@test.io", "Staff1 User", "inventory_staff", false, []uuid.UUID{env.Branch1ID})
	env.AuditorAuth = createUser("auditor@test.io", "Auditor User", "auditor", true, nil)

	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO product_units (organization_id, code, name) VALUES ($1,'PCS','Pieces') RETURNING id`, env.OrgID).Scan(&env.UnitPCS))

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO products (organization_id, base_unit_id, sku, name, purchase_price, selling_price, min_stock_level, reorder_point, max_stock_level, safety_stock, lead_time_days, track_batch, track_expiry)
		VALUES ($1,$2,'SKU-STD','Standard Valve',10,20,5,15,50,5,5,FALSE,FALSE) RETURNING id
	`, env.OrgID, env.UnitPCS).Scan(&env.ProdStdID))

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO products (organization_id, base_unit_id, sku, name, purchase_price, selling_price, min_stock_level, reorder_point, max_stock_level, safety_stock, lead_time_days, track_batch, track_expiry)
		VALUES ($1,$2,'SKU-EXP','Sterile Reagent',25,48,5,10,40,4,7,TRUE,TRUE) RETURNING id
	`, env.OrgID, env.UnitPCS).Scan(&env.ProdExpID))

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO suppliers (organization_id, supplier_code, business_name, status, lead_time_days)
		VALUES ($1,'SUP-1','Primary Test Supplier','ACTIVE',5) RETURNING id
	`, env.OrgID).Scan(&env.SupplierID))

	_, err = pool.Exec(ctx, `
		INSERT INTO supplier_products (organization_id, supplier_id, product_id, unit_cost, min_order_qty, lead_time_days, is_preferred)
		VALUES ($1,$2,$3,10,5,5,TRUE), ($1,$2,$4,25,5,7,TRUE)
	`, env.OrgID, env.SupplierID, env.ProdStdID, env.ProdExpID)
	require.NoError(t, err)

	env.Engine = service.NewInventoryEngine(pool)
	env.BatchSvc = service.NewBatchService(pool, env.Engine)
	env.POSvc = service.NewPurchaseOrderService(pool, env.Engine)
	env.GRNSvc = service.NewGRNService(pool, env.Engine)
	env.TransferSvc = service.NewTransferService(pool, env.Engine)
	env.AdjCntSvc = service.NewAdjustmentCountService(pool, env.Engine)
	env.ReorderSvc = service.NewReorderService(pool, env.POSvc)

	return env
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
}

func dec(v float64) decimal.Decimal {
	return decimal.NewFromFloat(v)
}
