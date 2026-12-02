-- 0002_inventory_ledger_and_procurement.down.sql

DROP TABLE IF EXISTS reorder_suggestions CASCADE;
DROP TABLE IF EXISTS reorder_policies CASCADE;
DROP TABLE IF EXISTS inventory_count_items CASCADE;
DROP TABLE IF EXISTS inventory_count_sessions CASCADE;
DROP TABLE IF EXISTS stock_adjustments CASCADE;
DROP TABLE IF EXISTS stock_transfer_items CASCADE;
DROP TABLE IF EXISTS stock_transfers CASCADE;
DROP TABLE IF EXISTS stock_reservations CASCADE;
DROP TRIGGER IF EXISTS trg_stock_ledger_immutable ON stock_ledger;
DROP FUNCTION IF EXISTS prevent_stock_ledger_mutation CASCADE;
DROP TABLE IF EXISTS stock_ledger CASCADE;
DROP TABLE IF EXISTS inventory_balances CASCADE;
DROP TABLE IF EXISTS grn_items CASCADE;
DROP TABLE IF EXISTS inventory_batches CASCADE;
DROP TABLE IF EXISTS goods_received_notes CASCADE;
DROP TABLE IF EXISTS purchase_order_items CASCADE;
DROP TABLE IF EXISTS purchase_orders CASCADE;
