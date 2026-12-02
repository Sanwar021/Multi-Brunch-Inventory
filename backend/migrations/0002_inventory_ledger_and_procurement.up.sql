-- 0002_inventory_ledger_and_procurement.up.sql
-- Purchase Orders, GRNs, Batches, Balances, Immutable Stock Ledger, Reservations, Transfers, Adjustments, Counts, Reorders

-- 1. Purchase Orders
CREATE TABLE purchase_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    po_number VARCHAR(60) NOT NULL,
    supplier_id UUID NOT NULL REFERENCES suppliers(id),
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    order_date DATE NOT NULL DEFAULT CURRENT_DATE,
    expected_delivery_date DATE NULL,
    currency CHAR(3) NOT NULL DEFAULT 'USD',
    subtotal NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (subtotal >= 0),
    discount_total NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (discount_total >= 0),
    tax_total NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax_total >= 0),
    grand_total NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (grand_total >= 0),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_RECEIVED', 'FULLY_RECEIVED', 'CLOSED', 'REJECTED', 'CANCELLED')),
    notes TEXT NOT NULL DEFAULT '',
    rejection_reason TEXT NOT NULL DEFAULT '',
    cancellation_reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    submitted_by UUID NULL REFERENCES users(id),
    submitted_at TIMESTAMPTZ NULL,
    approved_by UUID NULL REFERENCES users(id),
    approved_at TIMESTAMPTZ NULL,
    closed_by UUID NULL REFERENCES users(id),
    closed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, po_number)
);

CREATE INDEX idx_po_org_branch_status ON purchase_orders(organization_id, branch_id, status, order_date DESC);
CREATE INDEX idx_po_supplier ON purchase_orders(supplier_id, status);

CREATE TRIGGER trg_purchase_orders_updated_at
    BEFORE UPDATE ON purchase_orders FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE purchase_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id),
    unit_id UUID NOT NULL REFERENCES product_units(id),
    conversion_factor NUMERIC(18, 6) NOT NULL DEFAULT 1 CHECK (conversion_factor > 0),
    ordered_qty NUMERIC(18, 4) NOT NULL CHECK (ordered_qty > 0),
    base_ordered_qty NUMERIC(18, 4) NOT NULL CHECK (base_ordered_qty > 0),
    received_base_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (received_base_qty >= 0),
    rejected_base_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (rejected_base_qty >= 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    discount_pct NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (discount_pct >= 0 AND discount_pct <= 100),
    tax_rate NUMERIC(6, 2) NOT NULL DEFAULT 0 CHECK (tax_rate >= 0 AND tax_rate <= 100),
    line_total NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (line_total >= 0),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (received_base_qty <= base_ordered_qty)
);

CREATE INDEX idx_po_items_po ON purchase_order_items(purchase_order_id);

-- 2. Goods Received Notes (GRN)
CREATE TABLE goods_received_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    grn_number VARCHAR(60) NOT NULL,
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders(id),
    supplier_id UUID NOT NULL REFERENCES suppliers(id),
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    received_date DATE NOT NULL DEFAULT CURRENT_DATE,
    supplier_delivery_ref VARCHAR(120) NOT NULL DEFAULT '',
    inspection_notes TEXT NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'POSTED', 'CANCELLED')),
    idempotency_key VARCHAR(160) NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    posted_by UUID NULL REFERENCES users(id),
    posted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, grn_number)
);

CREATE INDEX idx_grn_org_branch ON goods_received_notes(organization_id, branch_id, status, received_date DESC);
CREATE INDEX idx_grn_po ON goods_received_notes(purchase_order_id);

CREATE TRIGGER trg_grn_updated_at
    BEFORE UPDATE ON goods_received_notes FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. Inventory Batches
CREATE TABLE inventory_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    product_id UUID NOT NULL REFERENCES products(id),
    supplier_id UUID NULL REFERENCES suppliers(id),
    grn_id UUID NULL REFERENCES goods_received_notes(id),
    source_batch_id UUID NULL REFERENCES inventory_batches(id),
    batch_number VARCHAR(100) NOT NULL,
    manufacturing_date DATE NULL,
    expiry_date DATE NULL,
    initial_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (initial_qty >= 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'QUARANTINED', 'EXPIRED', 'RECALLED', 'DEPLETED')),
    quarantine_reason TEXT NOT NULL DEFAULT '',
    recall_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, branch_id, warehouse_id, product_id, batch_number)
);

CREATE INDEX idx_batches_expiry ON inventory_batches(organization_id, expiry_date, status);
CREATE INDEX idx_batches_product_wh ON inventory_batches(product_id, warehouse_id, status, expiry_date);

CREATE TRIGGER trg_inventory_batches_updated_at
    BEFORE UPDATE ON inventory_batches FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 4. GRN Items
CREATE TABLE grn_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grn_id UUID NOT NULL REFERENCES goods_received_notes(id) ON DELETE CASCADE,
    po_item_id UUID NOT NULL REFERENCES purchase_order_items(id),
    product_id UUID NOT NULL REFERENCES products(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    batch_id UUID NULL REFERENCES inventory_batches(id),
    batch_number VARCHAR(100) NOT NULL DEFAULT '',
    manufacturing_date DATE NULL,
    expiry_date DATE NULL,
    received_qty NUMERIC(18, 4) NOT NULL CHECK (received_qty > 0),
    accepted_qty NUMERIC(18, 4) NOT NULL CHECK (accepted_qty >= 0),
    rejected_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (rejected_qty >= 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    inspection_notes TEXT NOT NULL DEFAULT '',
    rejection_reason TEXT NOT NULL DEFAULT '',
    CHECK (accepted_qty + rejected_qty = received_qty)
);

CREATE INDEX idx_grn_items_grn ON grn_items(grn_id);

-- 5. Inventory Balances (Transactional Projection)
CREATE TABLE inventory_balances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    product_id UUID NOT NULL REFERENCES products(id),
    batch_id UUID NULL REFERENCES inventory_batches(id),
    on_hand_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (on_hand_qty >= 0),
    reserved_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (reserved_qty >= 0),
    available_qty NUMERIC(18, 4) GENERATED ALWAYS AS (on_hand_qty - reserved_qty) STORED,
    incoming_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (incoming_qty >= 0),
    in_transit_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (in_transit_qty >= 0),
    quarantined_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (quarantined_qty >= 0),
    damaged_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (damaged_qty >= 0),
    avg_unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (avg_unit_cost >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (reserved_qty <= on_hand_qty),
    UNIQUE NULLS NOT DISTINCT (organization_id, branch_id, warehouse_id, storage_location_id, product_id, batch_id)
);

CREATE INDEX idx_balances_lookup ON inventory_balances(organization_id, branch_id, warehouse_id, product_id);
CREATE INDEX idx_balances_product ON inventory_balances(product_id, branch_id);
CREATE INDEX idx_balances_batch ON inventory_balances(batch_id) WHERE batch_id IS NOT NULL;

CREATE TRIGGER trg_inventory_balances_updated_at
    BEFORE UPDATE ON inventory_balances FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 6. Immutable Stock Ledger
CREATE TABLE stock_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_number VARCHAR(60) NOT NULL UNIQUE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    product_id UUID NOT NULL REFERENCES products(id),
    sku VARCHAR(80) NOT NULL,
    batch_id UUID NULL REFERENCES inventory_batches(id),
    transaction_type VARCHAR(40) NOT NULL
        CHECK (transaction_type IN (
            'PURCHASE_RECEIPT',
            'PURCHASE_RETURN',
            'STOCK_ISSUE',
            'STOCK_ADJUSTMENT',
            'TRANSFER_OUT',
            'TRANSFER_IN',
            'IN_TRANSIT_IN',
            'IN_TRANSIT_OUT',
            'RESERVATION',
            'RESERVATION_RELEASE',
            'COUNT_ADJUSTMENT',
            'QUARANTINE_IN',
            'QUARANTINE_OUT',
            'DAMAGE_RECORD',
            'REVERSAL',
            'PO_INCOMING',
            'PO_INCOMING_RELEASE'
        )),
    balance_bucket VARCHAR(20) NOT NULL
        CHECK (balance_bucket IN ('ON_HAND', 'RESERVED', 'INCOMING', 'IN_TRANSIT', 'QUARANTINED', 'DAMAGED')),
    quantity_change NUMERIC(18, 4) NOT NULL CHECK (quantity_change <> 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    total_cost NUMERIC(18, 4) NOT NULL DEFAULT 0,
    balance_after NUMERIC(18, 4) NOT NULL CHECK (balance_after >= 0),
    reference_type VARCHAR(50) NOT NULL,
    reference_id UUID NULL,
    reference_number VARCHAR(80) NOT NULL DEFAULT '',
    reversal_of_id UUID NULL REFERENCES stock_ledger(id),
    reason TEXT NOT NULL DEFAULT '',
    idempotency_key VARCHAR(160) NOT NULL DEFAULT '',
    transaction_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ledger_org_date ON stock_ledger(organization_id, transaction_date DESC);
CREATE INDEX idx_ledger_branch_wh_prod ON stock_ledger(branch_id, warehouse_id, product_id, transaction_date DESC);
CREATE INDEX idx_ledger_product ON stock_ledger(product_id, transaction_date DESC);
CREATE INDEX idx_ledger_batch ON stock_ledger(batch_id) WHERE batch_id IS NOT NULL;
CREATE INDEX idx_ledger_ref ON stock_ledger(reference_type, reference_id);

CREATE OR REPLACE FUNCTION prevent_stock_ledger_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'stock_ledger is append-only and immutable; use a reversing transaction instead';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_stock_ledger_immutable
    BEFORE UPDATE OR DELETE ON stock_ledger
    FOR EACH ROW EXECUTE FUNCTION prevent_stock_ledger_mutation();

-- 7. Stock Reservations
CREATE TABLE stock_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    reservation_number VARCHAR(60) NOT NULL UNIQUE,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    product_id UUID NOT NULL REFERENCES products(id),
    batch_id UUID NULL REFERENCES inventory_batches(id),
    reference_type VARCHAR(50) NOT NULL DEFAULT 'MANUAL',
    reference_id UUID NULL,
    reference_number VARCHAR(80) NOT NULL DEFAULT '',
    quantity NUMERIC(18, 4) NOT NULL CHECK (quantity > 0),
    released_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (released_qty >= 0),
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN ('ACTIVE', 'PARTIALLY_RELEASED', 'RELEASED', 'FULFILLED', 'CANCELLED')),
    expires_at TIMESTAMPTZ NULL,
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (released_qty <= quantity)
);

CREATE INDEX idx_reservations_lookup ON stock_reservations(organization_id, branch_id, product_id, status);

CREATE TRIGGER trg_stock_reservations_updated_at
    BEFORE UPDATE ON stock_reservations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 8. Stock Transfers
CREATE TABLE stock_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    transfer_number VARCHAR(60) NOT NULL,
    source_branch_id UUID NOT NULL REFERENCES branches(id),
    source_warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    destination_branch_id UUID NOT NULL REFERENCES branches(id),
    destination_warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'DISPATCHED', 'PARTIALLY_RECEIVED', 'RECEIVED', 'CLOSED', 'REJECTED', 'CANCELLED')),
    notes TEXT NOT NULL DEFAULT '',
    dispatch_reference VARCHAR(120) NOT NULL DEFAULT '',
    discrepancy_notes TEXT NOT NULL DEFAULT '',
    rejection_reason TEXT NOT NULL DEFAULT '',
    cancellation_reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    submitted_by UUID NULL REFERENCES users(id),
    submitted_at TIMESTAMPTZ NULL,
    approved_by UUID NULL REFERENCES users(id),
    approved_at TIMESTAMPTZ NULL,
    dispatched_by UUID NULL REFERENCES users(id),
    dispatched_at TIMESTAMPTZ NULL,
    received_by UUID NULL REFERENCES users(id),
    received_at TIMESTAMPTZ NULL,
    closed_by UUID NULL REFERENCES users(id),
    closed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, transfer_number),
    CHECK (source_warehouse_id <> destination_warehouse_id)
);

CREATE INDEX idx_transfers_org_status ON stock_transfers(organization_id, status, created_at DESC);
CREATE INDEX idx_transfers_branches ON stock_transfers(source_branch_id, destination_branch_id, status);

CREATE TRIGGER trg_stock_transfers_updated_at
    BEFORE UPDATE ON stock_transfers FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id UUID NOT NULL REFERENCES stock_transfers(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id),
    source_batch_id UUID NULL REFERENCES inventory_batches(id),
    source_storage_location_id UUID NULL REFERENCES storage_locations(id),
    dest_storage_location_id UUID NULL REFERENCES storage_locations(id),
    requested_qty NUMERIC(18, 4) NOT NULL CHECK (requested_qty > 0),
    dispatched_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (dispatched_qty >= 0),
    received_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (received_qty >= 0),
    damaged_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (damaged_qty >= 0),
    shortage_qty NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (shortage_qty >= 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    notes TEXT NOT NULL DEFAULT '',
    CHECK (received_qty + damaged_qty + shortage_qty <= dispatched_qty OR dispatched_qty = 0)
);

CREATE INDEX idx_transfer_items_transfer ON stock_transfer_items(transfer_id);

-- 9. Stock Adjustments
CREATE TABLE stock_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    adjustment_number VARCHAR(60) NOT NULL,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    product_id UUID NOT NULL REFERENCES products(id),
    batch_id UUID NULL REFERENCES inventory_batches(id),
    adjustment_type VARCHAR(30) NOT NULL
        CHECK (adjustment_type IN ('INCREASE', 'DECREASE', 'DAMAGE', 'LOSS', 'EXPIRY_WRITE_OFF', 'REVERSAL')),
    reason TEXT NOT NULL,
    quantity NUMERIC(18, 4) NOT NULL CHECK (quantity > 0),
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    total_cost NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (total_cost >= 0),
    requires_approval BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'POSTED', 'REJECTED', 'CANCELLED')),
    rejection_reason TEXT NOT NULL DEFAULT '',
    idempotency_key VARCHAR(160) NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    approved_by UUID NULL REFERENCES users(id),
    approved_at TIMESTAMPTZ NULL,
    posted_by UUID NULL REFERENCES users(id),
    posted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, adjustment_number)
);

CREATE INDEX idx_adjustments_org_branch ON stock_adjustments(organization_id, branch_id, status, created_at DESC);

CREATE TRIGGER trg_stock_adjustments_updated_at
    BEFORE UPDATE ON stock_adjustments FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 10. Physical Stock Counts
CREATE TABLE inventory_count_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    count_number VARCHAR(60) NOT NULL,
    branch_id UUID NOT NULL REFERENCES branches(id),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id),
    count_type VARCHAR(20) NOT NULL DEFAULT 'CYCLE' CHECK (count_type IN ('FULL', 'CYCLE', 'SPOT')),
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'COUNTING', 'SUBMITTED', 'POSTED', 'CANCELLED')),
    notes TEXT NOT NULL DEFAULT '',
    initiated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    submitted_at TIMESTAMPTZ NULL,
    posted_at TIMESTAMPTZ NULL,
    created_by UUID NOT NULL REFERENCES users(id),
    submitted_by UUID NULL REFERENCES users(id),
    posted_by UUID NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, count_number)
);

CREATE INDEX idx_count_sessions_org_branch ON inventory_count_sessions(organization_id, branch_id, status);

CREATE TRIGGER trg_inventory_count_sessions_updated_at
    BEFORE UPDATE ON inventory_count_sessions FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE inventory_count_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL REFERENCES inventory_count_sessions(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id),
    batch_id UUID NULL REFERENCES inventory_batches(id),
    storage_location_id UUID NULL REFERENCES storage_locations(id),
    system_qty_at_start NUMERIC(18, 4) NOT NULL DEFAULT 0,
    counted_qty NUMERIC(18, 4) NULL CHECK (counted_qty >= 0),
    system_qty_at_post NUMERIC(18, 4) NULL,
    variance_qty NUMERIC(18, 4) NULL,
    unit_cost NUMERIC(18, 4) NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    counted_by UUID NULL REFERENCES users(id),
    counted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_count_items_session ON inventory_count_items(session_id);

-- 11. Reorder Policies & Suggestions
CREATE TABLE reorder_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    branch_id UUID NULL REFERENCES branches(id) ON DELETE CASCADE,
    preferred_supplier_id UUID NULL REFERENCES suppliers(id) ON DELETE SET NULL,
    policy_type VARCHAR(30) NOT NULL DEFAULT 'MIN_MAX'
        CHECK (policy_type IN ('MIN_MAX', 'REORDER_POINT_EOQ', 'FIXED_QTY')),
    min_stock_level NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (min_stock_level >= 0),
    reorder_point NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (reorder_point >= 0),
    max_stock_level NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (max_stock_level >= 0),
    safety_stock NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),
    lead_time_days INT NOT NULL DEFAULT 7 CHECK (lead_time_days >= 0),
    demand_window_days INT NOT NULL DEFAULT 30 CHECK (demand_window_days > 0),
    min_order_qty NUMERIC(18, 4) NOT NULL DEFAULT 1 CHECK (min_order_qty >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE NULLS NOT DISTINCT (organization_id, product_id, branch_id)
);

CREATE TRIGGER trg_reorder_policies_updated_at
    BEFORE UPDATE ON reorder_policies FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE reorder_suggestions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    warehouse_id UUID NULL REFERENCES warehouses(id) ON DELETE SET NULL,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    preferred_supplier_id UUID NULL REFERENCES suppliers(id) ON DELETE SET NULL,
    policy_id UUID NULL REFERENCES reorder_policies(id) ON DELETE SET NULL,
    on_hand_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    reserved_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    available_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    incoming_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    in_transit_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    effective_projected_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    avg_daily_demand NUMERIC(18, 4) NOT NULL DEFAULT 0,
    lead_time_days INT NOT NULL DEFAULT 0,
    lead_time_demand NUMERIC(18, 4) NOT NULL DEFAULT 0,
    dynamic_reorder_point NUMERIC(18, 4) NOT NULL DEFAULT 0,
    stock_coverage_days NUMERIC(18, 2) NOT NULL DEFAULT 0,
    suggested_qty NUMERIC(18, 4) NOT NULL DEFAULT 0,
    urgency VARCHAR(20) NOT NULL CHECK (urgency IN ('URGENT', 'REORDER', 'EXCESS', 'OK')),
    explanation TEXT NOT NULL DEFAULT '',
    calculation_breakdown JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(30) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CONVERTED_TO_PO', 'DISMISSED')),
    converted_po_id UUID NULL REFERENCES purchase_orders(id) ON DELETE SET NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_reorder_suggestions_open ON reorder_suggestions(organization_id, branch_id, status, urgency);

CREATE TRIGGER trg_reorder_suggestions_updated_at
    BEFORE UPDATE ON reorder_suggestions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
