# Inventory Ledger Consistency Model & Transaction Boundaries

## 1. Fundamental Principle

**The immutable `stock_ledger` is the historical source of truth; `inventory_balances` is a transactionally maintained projection.**

No code path is permitted to update `inventory_balances` without simultaneously appending corresponding `stock_ledger` row(s) inside the **same PostgreSQL ACID transaction**, nor may any code path `UPDATE` or `DELETE` posted `stock_ledger` rows.

---

## 2. Balance Buckets & Invariants

Every row in `inventory_balances` is uniquely keyed by:
`(organization_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id)` using PostgreSQL `UNIQUE NULLS NOT DISTINCT`.

Each row maintains six non-negative `NUMERIC(18, 4)` quantity buckets:
1. `on_hand_qty` — Physical, unrestricted, non-quarantined stock in the warehouse/location.
2. `reserved_qty` — Stock allocated/held against `on_hand_qty` via active reservations.
3. `available_qty` — Database generated column: `on_hand_qty - reserved_qty`.
4. `incoming_qty` — Remaining expected quantity from `APPROVED` / `PARTIALLY_RECEIVED` Purchase Orders.
5. `in_transit_qty` — Quantity dispatched from a source branch/warehouse that has not yet been received or reconciled at the destination warehouse.
6. `quarantined_qty` — Stock held in quarantine/recall (`QUARANTINED` or `RECALLED` batches) and excluded from `on_hand_qty` / `available_qty`.
7. `damaged_qty` — Rejected (GRN) or damaged (Transfer/Adjustment) non-sellable stock.

### Database Constraints Enforced on `inventory_balances`
- `on_hand_qty >= 0`
- `reserved_qty >= 0`
- `reserved_qty <= on_hand_qty` (prevents negative `available_qty`)
- `incoming_qty >= 0`
- `in_transit_qty >= 0`
- `quarantined_qty >= 0`
- `damaged_qty >= 0`

### Expiry & Batch Restrictions
- At allocation, reservation, stock issue, and transfer dispatch time, queries join `inventory_batches` (when `batch_id IS NOT NULL`) and enforce `status = 'ACTIVE'` and `(expiry_date IS NULL OR expiry_date >= CURRENT_DATE)`.
- Expired, quarantined, recalled, and depleted batches cannot be allocated as sellable stock regardless of frontend state.

---

## 3. Immutable Ledger & Bucket Reconciliation

Every row in `stock_ledger` records:
- `balance_bucket` (`ON_HAND`, `RESERVED`, `INCOMING`, `IN_TRANSIT`, `QUARANTINED`, `DAMAGED`)
- `quantity_change` (signed `NUMERIC(18, 4)`)
- `balance_after` (the post-mutation bucket balance)
- `transaction_type` (`PURCHASE_RECEIPT`, `PURCHASE_RETURN`, `STOCK_ISSUE`, `STOCK_ADJUSTMENT`, `TRANSFER_OUT`, `TRANSFER_IN`, `IN_TRANSIT_IN`, `IN_TRANSIT_OUT`, `RESERVATION`, `RESERVATION_RELEASE`, `COUNT_ADJUSTMENT`, `QUARANTINE_IN`, `QUARANTINE_OUT`, `DAMAGE_RECORD`, `REVERSAL`, `PO_INCOMING`, `PO_INCOMING_RELEASE`)
- `reference_type`, `reference_id`, `reference_number`, `reversal_of_id`, `idempotency_key`

A PostgreSQL `BEFORE UPDATE OR DELETE` trigger (`prevent_stock_ledger_mutation`) rejects any modification or deletion of historical ledger rows. Corrections are recorded strictly as reversing and replacement transactions.

### Reconciliation Equation
For every `(branch_id, warehouse_id, storage_location_id, product_id, batch_id)` and every bucket `B`:
$$\sum_{\text{ledger} \in B} \text{quantity\_change} \equiv \text{inventory\_balances}[B]$$

The reconciliation service (`GET /api/v1/inventory/reconciliation`) computes this sum across all rows and verifies zero discrepancy.

---

## 4. Concurrency Control, Deadlock Prevention & Idempotency

### 4.1 Row-Level Locking (`SELECT ... FOR UPDATE`)
Every stock-mutating service executes inside a single PostgreSQL transaction:
1. Acquire `FOR UPDATE` locks on the parent business document (`purchase_orders`, `goods_received_notes`, `stock_transfers`, `stock_adjustments`, `inventory_count_sessions`, `stock_reservations`).
2. Re-verify document state inside the transaction after acquiring the lock (prevents double approval, double dispatch, double GRN posting, or over-receiving a PO under concurrent requests).
3. Ensure target `inventory_balances` rows exist via `INSERT ... ON CONFLICT DO NOTHING`, then lock all involved balance rows with `SELECT ... FOR UPDATE`.

### 4.2 Deterministic Lock Ordering
Whenever an operation locks multiple balance rows (e.g., multi-line GRN, multi-line transfer, count posting, transfer dispatch/receipt), target lock tuples `(branch_id, warehouse_id, storage_location_id, product_id, batch_id)` are **sorted deterministically in ascending lexicographical UUID order** prior to acquiring `SELECT ... FOR UPDATE`.
- For PO items, `purchase_order_items` are locked in `ORDER BY id ASC`.
- For Transfer items, `stock_transfer_items` are locked in `ORDER BY id ASC`.
This eliminates circular wait deadlocks under concurrent overlapping multi-line requests.

### 4.3 Transient Serialization/Deadlock Retries
A centralized transaction helper (`db.WithSerializableRetry` / `db.WithTx`) wraps critical transactions and retries cleanly on transient PostgreSQL serialization (`40001`) or deadlock (`40P01`) SQLSTATE codes with bounded jittered backoff.

### 4.4 Idempotency Keys
Critical posting endpoints (`POST /grns/{id}/post`, `POST /stock-transfers/{id}/dispatch`, `POST /stock-transfers/{id}/receive`, `POST /stock-adjustments/{id}/post`, `POST /reservations`) accept an `Idempotency-Key` header (or payload `idempotency_key`):
- Checked and recorded in `idempotency_records` (`UNIQUE (organization_id, operation_type, idempotency_key)`) inside the same DB transaction.
- Re-sending the same key with the same payload hash returns the original recorded response without creating duplicate stock movements.
- Sending the same key with a different payload hash returns `409 Conflict`.
- Additionally, document-state locks ensure that even without an explicit `Idempotency-Key` header, a GRN cannot be posted twice (`status != 'DRAFT'`) and a transfer cannot be dispatched twice (`status != 'APPROVED'`).

---

## 5. Transaction Boundaries by Workflow

| Workflow | Single Atomic DB Transaction |
|---|---|
| **PO Approval** | Lock PO -> verify `SUBMITTED` -> set `APPROVED` -> lock destination balance rows (ordered) -> increment `incoming_qty` + write `PO_INCOMING` ledger entry -> audit log |
| **GRN Posting** | Check idempotency -> lock GRN (`DRAFT`) & PO (`APPROVED`/`PARTIALLY_RECEIVED`) & PO items -> validate `accepted + rejected <= remaining_po_qty` & batch/expiry -> upsert `inventory_batches` -> lock balances -> decrement `incoming_qty`, increment `on_hand_qty` (accepted) & `damaged_qty` (rejected), update `avg_unit_cost`, append `stock_ledger` -> update PO received qtys & status -> save idempotency & audit log |
| **Transfer Dispatch** | Check idempotency -> lock transfer (`APPROVED`) & items -> lock source balances & batches (ordered) -> verify batch `ACTIVE` & non-expired & `available_qty >= qty` -> decrement source `on_hand_qty` (`TRANSFER_OUT`), increment dest `in_transit_qty` (`IN_TRANSIT_IN`) -> update transfer `DISPATCHED` -> save idempotency & audit log |
| **Transfer Receive** | Check idempotency -> lock transfer (`DISPATCHED`/`PARTIALLY_RECEIVED`) & items -> verify `accepted + damaged <= in_transit_remaining` -> upsert destination batch preserving provenance -> lock dest balances -> decrement dest `in_transit_qty` (`IN_TRANSIT_OUT`), increment dest `on_hand_qty` (`TRANSFER_IN`) & `damaged_qty` (`DAMAGE_RECORD`) -> update transfer status -> save idempotency & audit log |
| **Reservation** | Check idempotency -> lock matching active non-expired batch/balance -> verify `available_qty >= qty` -> increment `reserved_qty` (`RESERVATION`) -> create `stock_reservations` -> save idempotency & audit log |
| **Stock Adjustment** | Check idempotency -> lock adjustment (`APPROVED` or direct if permitted) -> lock balance -> verify `on_hand_qty` won't drop below `reserved_qty` -> update `on_hand_qty` or `damaged_qty` + append `stock_ledger` -> save idempotency & audit log |
| **Stock Count Posting** | Lock count session (`SUBMITTED`) & items -> lock current balances -> compute `variance_qty = counted_qty - current_on_hand_qty` -> apply non-zero variances to `on_hand_qty` + append `COUNT_ADJUSTMENT` ledger rows -> set session `POSTED` -> audit log |
