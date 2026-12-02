# Atlas Inventory & Procurement — System Architecture

## 1. Overview

Atlas Inventory & Procurement is an enterprise multi-branch inventory, warehouse, batch/expiry, and procurement management platform engineered around **strict database consistency**, **immutable ledger accounting**, and **branch-isolated RBAC**.

### Technology Stack
- **Frontend**: React 18, TypeScript, Vite, Tailwind CSS, shadcn/ui (Radix UI), TanStack Query, React Hook Form + Zod, Recharts, Lucide Icons.
- **Backend**: Go (`net/http` + `chi/v5`), `pgx/v5` (`pgxpool`), `shopspring/decimal`, `golang-jwt/jwt/v5`, `bcrypt`, `go-playground/validator/v10`, `gofpdf` (PDF exports), structured JSON logging via `log/slog`.
- **Database**: PostgreSQL 17 (`NUMERIC(18, 4)` for quantities & money, UTC `TIMESTAMPTZ`, UUID primary keys, row-level locking, trigger-enforced immutable ledger).
- **Infrastructure**: Docker & Docker Compose, embedded SQL migrations with up/down scripts, OpenAPI 3.0.3 documentation at `/api/docs` and `/api/openapi.yaml`.

---

## 2. Backend Layering (`backend/`)

```
backend/
├── cmd/server/main.go          # Application entry point, DI wiring, graceful shutdown
├── api/openapi.yaml            # OpenAPI 3.0.3 specification
├── migrations/                 # Versioned SQL up/down migrations (embedded via embed.FS)
└── internal/
    ├── config/                 # Typed environment configuration
    ├── db/                     # pgxpool lifecycle, transaction helper, migration runner
    ├── domain/                 # Canonical types, state enums, custom errors, permission constants
    ├── middleware/             # Correlation ID, slog request logger, auth, RBAC, branch guard, rate limiter
    ├── repository/             # PostgreSQL data access & deterministic FOR UPDATE queries
    ├── service/                # Transaction-scoped business rules, ledger engine, PO/GRN/transfer/reorder
    ├── handler/                # REST HTTP handlers, request validation, standardized JSON/CSV/PDF responses
    ├── pdf/                    # Enterprise PDF generator for PO, GRN, Transfers, and Reports
    └── seed/                   # Idempotent realistic demo dataset seeder
```

---

## 3. Core API Domains (`/api/v1`)

| Domain | Base Path | Key Responsibilities |
|---|---|---|
| Health & Docs | `/health`, `/api/docs`, `/api/openapi.yaml` | Liveness, readiness (DB ping), Swagger UI |
| Auth | `/api/v1/auth` | Login, refresh, logout (session revocation), me, change password |
| Users & Roles | `/api/v1/users`, `/api/v1/roles`, `/api/v1/permissions` | User lifecycle, role-permission matrix, branch access mapping |
| Organization | `/api/v1/organization`, `/api/v1/branches`, `/api/v1/warehouses`, `/api/v1/storage-locations` | Org profile, branch overview, warehouse & bin locations |
| Catalog | `/api/v1/products`, `/api/v1/categories`, `/api/v1/units` | SKU/barcode enforcement, UoM conversions, CSV import/export |
| Suppliers | `/api/v1/suppliers` | Supplier directory, supplier-product pricing, PO/GRN performance |
| Procurement | `/api/v1/purchase-orders`, `/api/v1/grns` | PO approval lifecycle, partial/full GRN posting, PDF export |
| Inventory Engine | `/api/v1/inventory`, `/api/v1/stock-ledger`, `/api/v1/reservations` | Balances, immutable ledger, reservations, ledger reconciliation |
| Transfers | `/api/v1/stock-transfers` | Multi-branch lifecycle, dispatch to in-transit, partial/damaged receipt |
| Batches & Expiry | `/api/v1/batches` | Batch search, expiry buckets, quarantine, recall, FEFO allocation |
| Adjustments & Counts | `/api/v1/stock-adjustments`, `/api/v1/inventory-counts` | Approval-gated adjustments, cycle/full counts with concurrent delta handling |
| Intelligence & Reports | `/api/v1/reorder-suggestions`, `/api/v1/analytics`, `/api/v1/reports`, `/api/v1/audit-logs` | Reorder calculation & draft PO conversion, charts, CSV/PDF reports, audit trail |

---

## 4. Security & Branch Isolation Model

1. **Authentication**: Bcrypt password hashing + short-lived HS256 JWT access tokens + database-backed refresh token sessions (`user_sessions`) supporting instant revocation on logout or deactivation.
2. **Rate Limiting**: Per-IP token-bucket limiter protecting authentication endpoints (`/auth/login`, `/auth/refresh`).
3. **RBAC**: Every endpoint declares required `permission` codes (`resource:action`) checked by backend middleware against the user's assigned roles.
4. **Branch Isolation**:
   - Users carry `all_branches_access` (Super Admin, Organization Admin, org-wide Auditor) or explicit `user_branch_access` rows.
   - Branch access middleware and service-level queries validate that requested `branch_id` (query param, path param, or payload) belongs to the user's authorized branches, returning `403 Forbidden` on unauthorized access attempts.
   - List endpoints automatically scope results to the user's authorized branches.
5. **Audit Trail**: All critical mutations record an immutable row in `audit_logs` capturing `user_id`, `branch_id`, `action`, `entity_type`, `entity_id`, `document_number`, `old_values`, `new_values`, `correlation_id`, and `ip_address`.

---

## 5. Frontend Structure (`frontend/src`)

- **Theme & Design System**: Luxury enterprise palette (warm off-white `#FAF9F6`, deep charcoal `#141820`, dark navy `#142648`, restrained champagne gold `#B8974A`, dark matte charcoal mode).
- **Navigation Sections**: Overview (Dashboard, Analytics), Inventory (All Products, Current Stock, Stock Ledger, Batches, Expiry Management, Stock Adjustments, Physical Stock Count), Procurement (Purchase Orders, Goods Received Notes, Suppliers, Reorder Suggestions), Transfers (All Transfers, Create Transfer, In-Transit Inventory), Organization (Branches, Warehouses, Storage Locations), Reports (Inventory, Procurement, Transfer, Expiry, Valuation, Reconciliation), Administration (Users, Roles & Permissions, Audit Logs, Organization Settings).
