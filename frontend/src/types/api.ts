export interface PageResult<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
  total_pages: number;
}

export interface RoleBrief {
  id: string;
  slug: string;
  name: string;
}

export interface User {
  id: string;
  organization_id: string;
  email: string;
  full_name: string;
  phone: string;
  job_title: string;
  all_branches_access: boolean;
  is_active: boolean;
  last_login_at?: string | null;
  roles: RoleBrief[];
  branch_ids: string[];
  permissions?: string[];
  created_at: string;
  updated_at: string;
}

export interface AuthTokensResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
  user: User;
}

export interface Organization {
  id: string;
  name: string;
  legal_name: string;
  tax_id: string;
  base_currency: string;
  timezone: string;
  email: string;
  phone: string;
  address: string;
  settings: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface Branch {
  id: string;
  organization_id: string;
  code: string;
  name: string;
  address: string;
  city: string;
  state: string;
  country: string;
  postal_code: string;
  phone: string;
  email: string;
  manager_name: string;
  default_warehouse_id?: string | null;
  settings: Record<string, unknown>;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface BranchOverview {
  branch: Branch;
  warehouse_count: number;
  sku_count: number;
  total_on_hand_units: string;
  total_available_units: string;
  stock_value: string;
  incoming_units: string;
  in_transit_in_units: string;
  outgoing_transfers: number;
  low_stock_products: number;
}

export interface Warehouse {
  id: string;
  organization_id: string;
  branch_id: string;
  branch_name?: string;
  code: string;
  name: string;
  warehouse_type: 'MAIN' | 'COLD_STORAGE' | 'QUARANTINE' | 'RETAIL' | 'GENERAL';
  address: string;
  is_default: boolean;
  is_active: boolean;
  created_at: string;
}

export interface StorageLocation {
  id: string;
  organization_id: string;
  branch_id: string;
  warehouse_id: string;
  warehouse_name?: string;
  branch_name?: string;
  code: string;
  name: string;
  aisle: string;
  rack: string;
  bin: string;
  location_type: 'STORAGE' | 'RECEIVING' | 'DISPATCH' | 'QUARANTINE' | 'DAMAGED';
  is_active: boolean;
}

export interface Role {
  id: string;
  organization_id: string;
  slug: string;
  name: string;
  description: string;
  is_system: boolean;
  permissions: string[];
}

export interface Permission {
  id: string;
  code: string;
  resource: string;
  action: string;
  description: string;
}

export interface ProductCategory {
  id: string;
  parent_id?: string | null;
  parent_name?: string;
  code: string;
  name: string;
  description: string;
  is_active: boolean;
}

export interface ProductUnit {
  id: string;
  code: string;
  name: string;
  precision_digits: number;
}

export interface UnitConversion {
  id: string;
  product_id?: string | null;
  from_unit_id: string;
  from_unit_code?: string;
  to_unit_id: string;
  to_unit_code?: string;
  conversion_factor: string;
}

export interface Product {
  id: string;
  organization_id: string;
  category_id?: string | null;
  category_name?: string;
  subcategory_id?: string | null;
  subcategory_name?: string;
  base_unit_id: string;
  base_unit_code?: string;
  base_unit_name?: string;
  sku: string;
  barcode: string;
  name: string;
  brand: string;
  description: string;
  image_url: string;
  purchase_price: string;
  selling_price: string;
  tax_rate: string;
  min_stock_level: string;
  reorder_point: string;
  max_stock_level: string;
  safety_stock: string;
  lead_time_days: number;
  track_batch: boolean;
  track_expiry: boolean;
  track_serial: boolean;
  is_active: boolean;
  total_on_hand?: string;
  total_available?: string;
  stock_value?: string;
  created_at: string;
  updated_at: string;
}

export interface Supplier {
  id: string;
  supplier_code: string;
  business_name: string;
  contact_person: string;
  email: string;
  phone: string;
  address: string;
  city: string;
  country: string;
  tax_id: string;
  payment_terms: string;
  lead_time_days: number;
  status: 'ACTIVE' | 'INACTIVE' | 'BLOCKED';
  notes: string;
  total_procurement_value?: string;
  outstanding_po_count?: number;
  outstanding_po_value?: string;
}

export interface SupplierProduct {
  id: string;
  supplier_id: string;
  product_id: string;
  product_sku?: string;
  product_name?: string;
  supplier_sku: string;
  unit_cost: string;
  min_order_qty: string;
  lead_time_days: number;
  is_preferred: boolean;
  notes: string;
}

export interface SupplierDetails {
  supplier: Supplier;
  products: SupplierProduct[];
  purchase_orders: PurchaseOrder[];
}

export interface InventoryBalance {
  id: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  storage_location_id?: string | null;
  location_code?: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  base_unit_code: string;
  batch_id?: string | null;
  batch_number?: string;
  batch_status?: string;
  expiry_date?: string | null;
  on_hand_qty: string;
  reserved_qty: string;
  available_qty: string;
  effective_available_qty: string;
  incoming_qty: string;
  in_transit_qty: string;
  quarantined_qty: string;
  damaged_qty: string;
  avg_unit_cost: string;
  stock_value: string;
  updated_at: string;
}

export interface StockLedgerEntry {
  id: string;
  transaction_number: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  product_id: string;
  product_name: string;
  sku: string;
  batch_id?: string | null;
  batch_number?: string;
  transaction_type: string;
  balance_bucket: string;
  quantity_change: string;
  unit_cost: string;
  total_cost: string;
  balance_after: string;
  reference_type: string;
  reference_id?: string | null;
  reference_number: string;
  reversal_of_id?: string | null;
  reason: string;
  transaction_date: string;
  created_by_name?: string;
  created_at: string;
}

export interface StockReservation {
  id: string;
  reservation_number: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  batch_id?: string | null;
  batch_number?: string;
  reference_type: string;
  reference_number: string;
  quantity: string;
  released_qty: string;
  remaining_qty: string;
  status: string;
  notes: string;
  created_at: string;
}

export interface InventoryBatch {
  id: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  supplier_name?: string;
  grn_id?: string | null;
  grn_number?: string;
  batch_number: string;
  manufacturing_date?: string | null;
  expiry_date?: string | null;
  days_to_expiry?: number | null;
  initial_qty: string;
  on_hand_qty: string;
  reserved_qty: string;
  available_qty: string;
  quarantined_qty: string;
  unit_cost: string;
  status: 'ACTIVE' | 'QUARANTINED' | 'EXPIRED' | 'RECALLED' | 'DEPLETED';
  quarantine_reason: string;
  recall_reason: string;
  created_at: string;
}

export interface ExpiryOverview {
  expired_count: number;
  expired_qty: string;
  expired_value: string;
  expiring_30_count: number;
  expiring_30_qty: string;
  expiring_30_value: string;
  expiring_90_count: number;
  quarantined_count: number;
  branch_breakdown: {
    branch_id: string;
    branch_name: string;
    expired_count: number;
    expiring_30_count: number;
    at_risk_value: string;
  }[];
  urgent_batches: InventoryBatch[];
}

export interface PurchaseOrderItem {
  id: string;
  purchase_order_id: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  track_batch: boolean;
  track_expiry: boolean;
  unit_id: string;
  unit_code: string;
  conversion_factor: string;
  ordered_qty: string;
  base_ordered_qty: string;
  received_base_qty: string;
  rejected_base_qty: string;
  remaining_base_qty: string;
  unit_cost: string;
  discount_pct: string;
  tax_rate: string;
  line_total: string;
  notes: string;
}

export interface PurchaseOrder {
  id: string;
  po_number: string;
  supplier_id: string;
  supplier_name: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  order_date: string;
  expected_delivery_date?: string | null;
  is_overdue: boolean;
  currency: string;
  subtotal: string;
  discount_total: string;
  tax_total: string;
  grand_total: string;
  status: string;
  notes: string;
  rejection_reason: string;
  cancellation_reason: string;
  created_by_name?: string;
  approved_by_name?: string;
  approved_at?: string | null;
  items?: PurchaseOrderItem[];
  created_at: string;
}

export interface GRNItem {
  id: string;
  po_item_id: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  batch_id?: string | null;
  batch_number: string;
  manufacturing_date?: string | null;
  expiry_date?: string | null;
  received_qty: string;
  accepted_qty: string;
  rejected_qty: string;
  unit_cost: string;
  inspection_notes: string;
  rejection_reason: string;
}

export interface GoodsReceivedNote {
  id: string;
  grn_number: string;
  purchase_order_id: string;
  po_number: string;
  supplier_id: string;
  supplier_name: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  received_date: string;
  supplier_delivery_ref: string;
  inspection_notes: string;
  status: 'DRAFT' | 'POSTED' | 'CANCELLED';
  created_by_name?: string;
  posted_by_name?: string;
  posted_at?: string | null;
  items?: GRNItem[];
  created_at: string;
}

export interface StockTransferItem {
  id: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  source_batch_id?: string | null;
  batch_number?: string;
  expiry_date?: string | null;
  requested_qty: string;
  dispatched_qty: string;
  received_qty: string;
  damaged_qty: string;
  shortage_qty: string;
  remaining_in_transit_qty: string;
  unit_cost: string;
  notes: string;
}

export interface StockTransfer {
  id: string;
  transfer_number: string;
  source_branch_id: string;
  source_branch_name: string;
  source_warehouse_id: string;
  source_warehouse_name: string;
  destination_branch_id: string;
  destination_branch_name: string;
  destination_warehouse_id: string;
  destination_warehouse_name: string;
  status: string;
  notes: string;
  dispatch_reference: string;
  discrepancy_notes: string;
  rejection_reason: string;
  cancellation_reason: string;
  created_by_name?: string;
  dispatched_at?: string | null;
  received_at?: string | null;
  items?: StockTransferItem[];
  created_at: string;
}

export interface StockAdjustment {
  id: string;
  adjustment_number: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  batch_id?: string | null;
  batch_number?: string;
  adjustment_type: string;
  reason: string;
  quantity: string;
  unit_cost: string;
  total_cost: string;
  requires_approval: boolean;
  status: string;
  rejection_reason: string;
  created_by_name?: string;
  created_at: string;
}

export interface InventoryCountItem {
  id: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  batch_id?: string | null;
  batch_number?: string;
  system_qty_at_start: string;
  current_system_qty: string;
  counted_qty?: string | null;
  system_qty_at_post?: string | null;
  variance_qty?: string | null;
  unit_cost: string;
  notes: string;
}

export interface InventoryCountSession {
  id: string;
  count_number: string;
  branch_id: string;
  branch_name: string;
  warehouse_id: string;
  warehouse_name: string;
  count_type: string;
  status: string;
  notes: string;
  initiated_at: string;
  submitted_at?: string | null;
  posted_at?: string | null;
  created_by_name?: string;
  items?: InventoryCountItem[];
}

export interface ReorderPolicy {
  id: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  branch_id?: string | null;
  branch_name: string;
  preferred_supplier_id?: string | null;
  supplier_name: string;
  policy_type: 'MIN_MAX' | 'REORDER_POINT_EOQ' | 'FIXED_QTY';
  min_stock_level: string;
  reorder_point: string;
  max_stock_level: string;
  safety_stock: string;
  lead_time_days: number;
  demand_window_days: number;
  min_order_qty: string;
  is_active: boolean;
}

export interface ReorderSuggestion {
  id: string;
  branch_id: string;
  branch_name: string;
  warehouse_id?: string | null;
  warehouse_name?: string;
  product_id: string;
  product_sku: string;
  product_name: string;
  preferred_supplier_id?: string | null;
  supplier_name?: string;
  on_hand_qty: string;
  reserved_qty: string;
  available_qty: string;
  incoming_qty: string;
  in_transit_qty: string;
  effective_projected_qty: string;
  avg_daily_demand: string;
  lead_time_days: number;
  lead_time_demand: string;
  dynamic_reorder_point: string;
  stock_coverage_days: string;
  suggested_qty: string;
  estimated_unit_cost: string;
  estimated_replenishment_date: string;
  urgency: 'URGENT' | 'REORDER' | 'EXCESS' | 'OK';
  explanation: string;
  calculation_breakdown: Record<string, unknown>;
  status: string;
  converted_po_id?: string | null;
  generated_at: string;
}

export interface DashboardMetrics {
  total_inventory_value: string;
  total_skus: number;
  total_on_hand_units: string;
  available_inventory: string;
  low_stock_products: number;
  near_expiry_products: number;
  expired_inventory: number;
  pending_purchase_orders: number;
  pending_grns: number;
  pending_stock_transfers: number;
  in_transit_stock: string;
  monthly_procurement_value: string;
  stock_movement_volume: string;
  inventory_value_by_branch: { branch_id: string; branch_name: string; value: string; units: string }[];
  stock_by_category: { category: string; units: string; value: string }[];
  monthly_purchase_trends: { month: string; value: string; count: number }[];
  stock_movement_trends: { date: string; inbound: string; outbound: string; transfer: string }[];
  branch_comparison: { branch_name: string; stock_value: string; available_units: string; in_transit_units: string; low_stock_skus: number }[];
  expiry_analysis: { bucket: string; units: string; value: string; count: number }[];
  supplier_comparison: { supplier_name: string; total_value: string; po_count: number }[];
}

export interface ReportTable {
  report_type: string;
  title: string;
  generated_at: string;
  headers: string[];
  rows: string[][];
  summary: Record<string, string>;
}

export interface ReconciliationReport {
  checked_rows: number;
  discrepancy_count: number;
  consistent: boolean;
  discrepancies: {
    balance_id: string;
    branch_name: string;
    warehouse_name: string;
    product_sku: string;
    product_name: string;
    batch_number?: string;
    bucket: string;
    balance_qty: string;
    ledger_sum_qty: string;
    discrepancy_qty: string;
  }[];
  checked_at: string;
}

export interface AuditLog {
  id: string;
  user_name?: string;
  user_email?: string;
  branch_name?: string;
  action: string;
  entity_type: string;
  entity_id?: string | null;
  document_number: string;
  old_values?: Record<string, unknown> | null;
  new_values?: Record<string, unknown> | null;
  correlation_id: string;
  ip_address: string;
  created_at: string;
}
