package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/atlas-inventory/backend/api"
	"github.com/atlas-inventory/backend/internal/config"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/handler"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

func BuildRouter(pool *pgxpool.Pool, cfg *config.Config, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(middleware.CorrelationAndLogging(logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Idempotency-Key", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID", "Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	auditRepo := repository.NewAuditRepository(pool)
	authSvc := service.NewAuthService(pool, cfg)
	userSvc := service.NewUserService(pool, cfg)
	orgSvc := service.NewOrgService(pool)
	catSvc := service.NewCatalogService(pool)
	supSvc := service.NewSupplierService(pool)
	engine := service.NewInventoryEngine(pool)
	batchSvc := service.NewBatchService(pool, engine)
	poSvc := service.NewPurchaseOrderService(pool, engine)
	grnSvc := service.NewGRNService(pool, engine)
	trSvc := service.NewTransferService(pool, engine)
	adjCntSvc := service.NewAdjustmentCountService(pool, engine)
	reorderSvc := service.NewReorderService(pool, poSvc)
	analyticsSvc := service.NewAnalyticsReportsService(pool)

	authH := handler.NewAuthHandler(authSvc, userSvc)
	orgH := handler.NewOrgHandler(orgSvc)
	catH := handler.NewCatalogHandler(catSvc)
	supH := handler.NewSupplierHandler(supSvc)
	invH := handler.NewInventoryHandler(engine, batchSvc)
	procH := handler.NewProcurementHandler(poSvc, grnSvc, orgSvc)
	opsH := handler.NewOperationsHandler(trSvc, adjCntSvc, orgSvc)
	intelH := handler.NewIntelligenceHandler(reorderSvc, analyticsSvc, orgSvc, auditRepo)

	authMW := middleware.NewAuthMiddleware(pool, cfg.JWTAccessSecret)
	authRateLimiter := middleware.NewRateLimiter(cfg.AuthRateLimitPerMinute)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			handler.WriteError(w, domain.NewInternalError("database unreachable", err))
			return
		}
		handler.WriteJSON(w, http.StatusOK, map[string]any{"status": "healthy", "time": time.Now().UTC()})
	})

	r.Get("/api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		b, err := api.Spec.ReadFile("openapi.yaml")
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(b)
	})

	r.Get("/api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerHTML))
	})

	r.Route("/api/v1", func(apiRouter chi.Router) {
		apiRouter.Group(func(pub chi.Router) {
			pub.Use(authRateLimiter.Limit)
			pub.Post("/auth/login", authH.Login)
			pub.Post("/auth/refresh", authH.Refresh)
		})

		apiRouter.Group(func(priv chi.Router) {
			priv.Use(authMW.Authenticate)

			priv.Post("/auth/logout", authH.Logout)
			priv.Get("/auth/me", authH.Me)
			priv.Post("/auth/change-password", authH.ChangePassword)

			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Get("/users", authH.ListUsers)
			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Post("/users", authH.CreateUser)
			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Get("/users/{id}", authH.GetUser)
			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Put("/users/{id}", authH.UpdateUser)
			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Post("/users/{id}/activate", authH.ActivateUser)
			priv.With(middleware.RequirePermission(domain.PermAdminUsers)).Post("/users/{id}/deactivate", authH.DeactivateUser)

			priv.With(middleware.RequirePermission(domain.PermAdminRoles)).Get("/permissions", authH.ListPermissions)
			priv.With(middleware.RequirePermission(domain.PermAdminRoles)).Get("/roles", authH.ListRoles)
			priv.With(middleware.RequirePermission(domain.PermAdminRoles)).Post("/roles", authH.CreateRole)
			priv.With(middleware.RequirePermission(domain.PermAdminRoles)).Put("/roles/{id}", authH.UpdateRole)

			priv.With(middleware.RequirePermission(domain.PermAdminAudit)).Get("/audit-logs", intelH.ListAuditLogs)

			priv.With(middleware.RequirePermission(domain.PermOrgRead)).Get("/organization", orgH.GetOrganization)
			priv.With(middleware.RequirePermission(domain.PermOrgManage)).Put("/organization", orgH.UpdateOrganization)

			priv.With(middleware.RequirePermission(domain.PermBranchesRead)).Get("/branches", orgH.ListBranches)
			priv.With(middleware.RequirePermission(domain.PermBranchesRead)).Get("/branches/{id}", orgH.GetBranchOverview)
			priv.With(middleware.RequirePermission(domain.PermBranchesWrite)).Post("/branches", orgH.CreateBranch)
			priv.With(middleware.RequirePermission(domain.PermBranchesWrite)).Put("/branches/{id}", orgH.UpdateBranch)

			priv.With(middleware.RequirePermission(domain.PermWarehousesRead)).Get("/warehouses", orgH.ListWarehouses)
			priv.With(middleware.RequirePermission(domain.PermWarehousesWrite)).Post("/warehouses", orgH.CreateWarehouse)
			priv.With(middleware.RequirePermission(domain.PermWarehousesWrite)).Put("/warehouses/{id}", orgH.UpdateWarehouse)

			priv.With(middleware.RequirePermission(domain.PermWarehousesRead)).Get("/storage-locations", orgH.ListStorageLocations)
			priv.With(middleware.RequirePermission(domain.PermWarehousesWrite)).Post("/storage-locations", orgH.CreateStorageLocation)

			priv.With(middleware.RequirePermission(domain.PermProductsRead)).Get("/categories", catH.ListCategories)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Post("/categories", catH.CreateCategory)

			priv.With(middleware.RequirePermission(domain.PermProductsRead)).Get("/units", catH.ListUnits)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Post("/units", catH.CreateUnit)
			priv.With(middleware.RequirePermission(domain.PermProductsRead)).Get("/units/conversions", catH.ListUnitConversions)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Post("/units/conversions", catH.CreateUnitConversion)

			priv.With(middleware.RequirePermission(domain.PermProductsRead)).Get("/products", catH.ListProducts)
			priv.With(middleware.RequirePermission(domain.PermProductsExport)).Get("/products/export", catH.ExportProductsCSV)
			priv.With(middleware.RequirePermission(domain.PermProductsImport)).Post("/products/import", catH.ImportProductsCSV)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Post("/products", catH.CreateProduct)
			priv.With(middleware.RequirePermission(domain.PermProductsRead)).Get("/products/{id}", catH.GetProduct)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Put("/products/{id}", catH.UpdateProduct)
			priv.With(middleware.RequirePermission(domain.PermProductsWrite)).Post("/products/{id}/archive", catH.ArchiveProduct)

			priv.With(middleware.RequirePermission(domain.PermSuppliersRead)).Get("/suppliers", supH.ListSuppliers)
			priv.With(middleware.RequirePermission(domain.PermSuppliersWrite)).Post("/suppliers", supH.CreateSupplier)
			priv.With(middleware.RequirePermission(domain.PermSuppliersRead)).Get("/suppliers/{id}", supH.GetSupplier)
			priv.With(middleware.RequirePermission(domain.PermSuppliersWrite)).Put("/suppliers/{id}", supH.UpdateSupplier)
			priv.With(middleware.RequirePermission(domain.PermSuppliersWrite)).Post("/suppliers/{id}/products", supH.UpsertSupplierProduct)

			priv.With(middleware.RequirePermission(domain.PermPORead)).Get("/purchase-orders", procH.ListPOs)
			priv.With(middleware.RequirePermission(domain.PermPOWrite)).Post("/purchase-orders", procH.CreatePO)
			priv.With(middleware.RequirePermission(domain.PermPORead)).Get("/purchase-orders/{id}", procH.GetPO)
			priv.With(middleware.RequirePermission(domain.PermPOWrite)).Put("/purchase-orders/{id}", procH.UpdatePO)
			priv.With(middleware.RequirePermission(domain.PermPOSubmit)).Post("/purchase-orders/{id}/submit", procH.SubmitPO)
			priv.With(middleware.RequirePermission(domain.PermPOApprove)).Post("/purchase-orders/{id}/approve", procH.ApprovePO)
			priv.With(middleware.RequirePermission(domain.PermPOApprove)).Post("/purchase-orders/{id}/reject", procH.RejectPO)
			priv.With(middleware.RequirePermission(domain.PermPOCancel)).Post("/purchase-orders/{id}/cancel", procH.CancelPO)
			priv.With(middleware.RequirePermission(domain.PermPOCancel)).Post("/purchase-orders/{id}/close", procH.ClosePO)
			priv.With(middleware.RequirePermission(domain.PermPORead)).Get("/purchase-orders/{id}/pdf", procH.ExportPOPDF)

			priv.With(middleware.RequirePermission(domain.PermGRNRead)).Get("/grns", procH.ListGRNs)
			priv.With(middleware.RequirePermission(domain.PermGRNWrite)).Post("/grns", procH.CreateGRN)
			priv.With(middleware.RequirePermission(domain.PermGRNRead)).Get("/grns/{id}", procH.GetGRN)
			priv.With(middleware.RequirePermission(domain.PermGRNPost)).Post("/grns/{id}/post", procH.PostGRN)
			priv.With(middleware.RequirePermission(domain.PermGRNRead)).Get("/grns/{id}/pdf", procH.ExportGRNPDF)

			priv.With(middleware.RequirePermission(domain.PermInventoryRead)).Get("/inventory/balances", invH.ListBalances)
			priv.With(middleware.RequirePermission(domain.PermInventoryAdjust)).Post("/inventory/issue", invH.IssueStock)
			priv.With(middleware.RequirePermission(domain.PermInventoryReconcile)).Get("/inventory/reconciliation", invH.Reconcile)

			priv.With(middleware.RequirePermission(domain.PermLedgerRead)).Get("/stock-ledger", invH.ListLedger)
			priv.With(middleware.RequirePermission(domain.PermInventoryApproveAdj)).Post("/stock-ledger/{id}/reverse", invH.ReverseLedger)

			priv.With(middleware.RequirePermission(domain.PermInventoryRead)).Get("/reservations", invH.ListReservations)
			priv.With(middleware.RequirePermission(domain.PermInventoryReserve)).Post("/reservations", invH.CreateReservation)
			priv.With(middleware.RequirePermission(domain.PermInventoryReserve)).Post("/reservations/{id}/release", invH.ReleaseReservation)
			priv.With(middleware.RequirePermission(domain.PermInventoryReserve)).Post("/reservations/{id}/fulfill", invH.FulfillReservation)

			priv.With(middleware.RequirePermission(domain.PermBatchesRead)).Get("/batches", invH.ListBatches)
			priv.With(middleware.RequirePermission(domain.PermBatchesRead)).Get("/batches/expiry-overview", invH.GetExpiryOverview)
			priv.With(middleware.RequirePermission(domain.PermBatchesRead)).Get("/batches/fefo-allocate", invH.SuggestFEFO)
			priv.With(middleware.RequirePermission(domain.PermBatchesManage)).Post("/batches/sweep-expired", invH.SweepExpiredBatches)
			priv.With(middleware.RequirePermission(domain.PermBatchesRead)).Get("/batches/{id}", invH.GetBatch)
			priv.With(middleware.RequirePermission(domain.PermBatchesManage)).Post("/batches/{id}/quarantine", invH.QuarantineBatch)
			priv.With(middleware.RequirePermission(domain.PermBatchesManage)).Post("/batches/{id}/release", invH.ReleaseBatchQuarantine)
			priv.With(middleware.RequirePermission(domain.PermBatchesManage)).Post("/batches/{id}/recall", invH.RecallBatch)

			priv.With(middleware.RequirePermission(domain.PermTransfersRead)).Get("/stock-transfers", opsH.ListTransfers)
			priv.With(middleware.RequirePermission(domain.PermTransfersWrite)).Post("/stock-transfers", opsH.CreateTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersRead)).Get("/stock-transfers/{id}", opsH.GetTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersWrite)).Post("/stock-transfers/{id}/submit", opsH.SubmitTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersApprove)).Post("/stock-transfers/{id}/approve", opsH.ApproveTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersApprove)).Post("/stock-transfers/{id}/reject", opsH.RejectTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersWrite)).Post("/stock-transfers/{id}/cancel", opsH.CancelTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersDispatch)).Post("/stock-transfers/{id}/dispatch", opsH.DispatchTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersReceive)).Post("/stock-transfers/{id}/receive", opsH.ReceiveTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersApprove)).Post("/stock-transfers/{id}/close", opsH.CloseTransfer)
			priv.With(middleware.RequirePermission(domain.PermTransfersRead)).Get("/stock-transfers/{id}/pdf", opsH.ExportTransferPDF)

			priv.With(middleware.RequirePermission(domain.PermInventoryRead)).Get("/stock-adjustments", opsH.ListAdjustments)
			priv.With(middleware.RequirePermission(domain.PermInventoryAdjust)).Post("/stock-adjustments", opsH.CreateAdjustment)
			priv.With(middleware.RequirePermission(domain.PermInventoryApproveAdj)).Post("/stock-adjustments/{id}/approve", opsH.ApproveAdjustment)
			priv.With(middleware.RequirePermission(domain.PermInventoryApproveAdj)).Post("/stock-adjustments/{id}/reject", opsH.RejectAdjustment)
			priv.With(middleware.RequireAnyPermission(domain.PermInventoryApproveAdj, domain.PermInventoryAdjust)).Post("/stock-adjustments/{id}/post", opsH.PostAdjustment)

			priv.With(middleware.RequirePermission(domain.PermCountsRead)).Get("/inventory-counts", opsH.ListCountSessions)
			priv.With(middleware.RequirePermission(domain.PermCountsWrite)).Post("/inventory-counts", opsH.CreateCountSession)
			priv.With(middleware.RequirePermission(domain.PermCountsRead)).Get("/inventory-counts/{id}", opsH.GetCountSession)
			priv.With(middleware.RequirePermission(domain.PermCountsWrite)).Post("/inventory-counts/{id}/record", opsH.RecordCountItems)
			priv.With(middleware.RequirePermission(domain.PermCountsWrite)).Post("/inventory-counts/{id}/submit", opsH.SubmitCountSession)
			priv.With(middleware.RequirePermission(domain.PermCountsPost)).Post("/inventory-counts/{id}/post", opsH.PostCountSession)

			priv.With(middleware.RequirePermission(domain.PermReordersRead)).Get("/reorder-suggestions", intelH.ListSuggestions)
			priv.With(middleware.RequirePermission(domain.PermReordersGenerate)).Post("/reorder-suggestions/generate", intelH.GenerateSuggestions)
			priv.With(middleware.RequirePermission(domain.PermReordersConvert)).Post("/reorder-suggestions/convert-to-po", intelH.ConvertSuggestionsToPO)
			priv.With(middleware.RequirePermission(domain.PermReordersRead)).Get("/reorder-suggestions/policies", intelH.ListPolicies)
			priv.With(middleware.RequirePermission(domain.PermReordersGenerate)).Put("/reorder-suggestions/policies", intelH.UpsertPolicy)

			priv.With(middleware.RequirePermission(domain.PermDashboardRead)).Get("/analytics/dashboard", intelH.GetDashboard)
			priv.With(middleware.RequirePermission(domain.PermReportsRead)).Get("/reports", intelH.GetReport)
		})
	})

	return r
}

const swaggerHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title>Atlas Inventory API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
  <style>body { margin: 0; background: #FAF9F6; }</style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({ url: '/api/openapi.yaml', dom_id: '#swagger-ui' });
  </script>
</body>
</html>`
