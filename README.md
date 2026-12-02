# Atlas Multi-Branch Inventory & Procurement Platform

An enterprise-grade multi-branch inventory, warehouse, batch/expiry, immutable stock ledger, and procurement management system built with **Go (Chi + pgx/v5)**, **PostgreSQL 17**, and **React + TypeScript + Tailwind CSS + shadcn/ui**.

---

## Core Engineering Highlights

- **Immutable Stock Ledger + Transactional Balance Projections**: Every inventory-changing event appends immutable row(s) to `stock_ledger` (enforced via PostgreSQL `BEFORE UPDATE OR DELETE` trigger) and updates `inventory_balances` atomically inside one PostgreSQL ACID transaction.
- **Zero Race Conditions Under Concurrency**:
  - Row-level `SELECT ... FOR UPDATE` locks acquired in **deterministic ascending UUID order** to prevent deadlocks.
  - Database `CHECK` constraints guaranteeing `on_hand_qty >= 0`, `reserved_qty >= 0`, `reserved_qty <= on_hand_qty`, `incoming_qty >= 0`, `in_transit_qty >= 0`.
  - Advisory-locked `idempotency_records` preventing duplicate GRN posts, duplicate transfer dispatches/receipts, or double adjustments.
- **Branch-Isolated RBAC**: 7 configurable enterprise roles (`super_admin`, `org_admin`, `procurement_manager`, `branch_manager`, `inventory_manager`, `inventory_staff`, `auditor`) enforced at every API endpoint and database query.
- **Batch, Lot & FEFO Expiry Control**: Tracks manufacturing dates, expiry dates, quarantine/recall workflows, and blocks expired/quarantined/recalled stock from normal allocation at the backend transaction level.
- **Reorder Intelligence**: Computes effective projected stock (`available + incoming + in_transit`), historical daily demand velocity, lead-time demand, and dynamic reorder points with transparent calculation breakdowns and Draft PO conversion.
- **Enterprise Exports & Docs**: OpenAPI 3.0.3 specification, interactive Swagger UI (`/api/docs`), CSV product bulk import/export, and PDF documents for Purchase Orders, GRNs, Transfers, and Reports.

---

## Architecture & Consistency Documentation

- [System Architecture](docs/ARCHITECTURE.md)
- [Inventory Ledger Consistency Model & Transaction Boundaries](docs/INVENTORY_CONSISTENCY.md)
- OpenAPI 3.0.3 Spec: `backend/api/openapi.yaml` (served live at `/api/openapi.yaml` and `/api/docs`)

---

## Quick Start with Docker Compose

1. Copy the environment configuration:
   ```bash
   cp .env.example .env
   ```
2. Build and launch PostgreSQL, Go API, and React UI:
   ```bash
   docker compose up --build -d
   ```
3. Access the platform:
   - **Web Application**: http://localhost:3000
   - **REST API**: http://localhost:8080/api/v1
   - **Swagger API Docs**: http://localhost:8080/api/docs
   - **Health Check**: http://localhost:8080/health

> **Clean Database Mode**: To start with an empty organization database (without sample demo data), set `SEED_DEMO_DATA=false` in `.env` before starting.

---

## Local Development Setup (Without Docker)

### Prerequisites
- Go 1.24+
- Node.js 20+
- PostgreSQL 16+ / 17

### 1. Backend
```bash
cd backend
cp ../.env.example .env
# Edit DATABASE_URL in .env to point to your PostgreSQL instance
go mod download
go run ./cmd/server
```
Migrations (`backend/migrations/*.up.sql`) and demo seeding (`SEED_DEMO_DATA=true`) run automatically on startup.

### 2. Frontend
```bash
cd frontend
npm install
npm run dev
```
Vite dev server runs on `http://localhost:5173` and proxies `/api` and `/health` to `http://localhost:8080`.

---

## Demo Accounts (Sample Data)

When `SEED_DEMO_DATA=true` is enabled, the database is seeded with a sample Bangladeshi cigarette & tobacco enterprise (**Bengal Leaf Tobacco & Cigarette Industries (Sample)**), 4 branches (`DHK-HQ`, `CTG-HUB`, `KUS-PLT`, `SYL-DEP`), 6 warehouses, 34 authentic products (cigarettes, tobacco leaf grades, filter tow, flavors, and NBR revenue bandrolls) in **BDT (`৳`)**, 6 suppliers, and ledger-consistent sample transactions.

All demo accounts share the password: **`AtlasDemo@2026`**

| Role | Email | Branch Scope | Purpose |
|---|---|---|---|
| **Super Administrator** | `superadmin@atlas-demo.io` | All Branches | Unrestricted system access |
| **Organization Admin** | `admin@atlas-demo.io` | All Branches | Org settings, users, roles, full operations |
| **Procurement Manager** | `procurement@atlas-demo.io` | All Branches | Suppliers, PO approvals, GRNs, reorders |
| **Branch Manager** | `branch.dhk@atlas-demo.io` | `DHK-HQ` only | Dhaka plant & hub isolation & approvals |
| **Inventory Manager** | `inventory@atlas-demo.io` | `DHK-HQ`, `CTG-HUB` | Catalog, batches, quarantine, adjustments, counts |
| **Inventory Staff** | `staff.ctg@atlas-demo.io` | `CTG-HUB` only | Chattogram depot drafts, counts, transfer receiving |
| **Auditor (Read-Only)** | `auditor@atlas-demo.io` | All Branches | Read-only inspection, reconciliation, audit logs |

---

## Running Automated Tests

All integration and concurrency tests run directly against a real PostgreSQL instance (no mocked ledger repositories).

```bash
cd backend
# Set TEST_DATABASE_URL to a dedicated PostgreSQL test database
export TEST_DATABASE_URL="postgres://atlas_user:atlas_secure_pass@localhost:5432/atlas_inventory_test?sslmode=disable"
go test -v -count=1 ./...
```

Frontend typechecking and production bundle verification:
```bash
cd frontend
npm run lint
npm run build
```
