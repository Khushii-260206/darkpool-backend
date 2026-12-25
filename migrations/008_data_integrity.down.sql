DROP TRIGGER IF EXISTS trg_assets_listed_change ON assets;
DROP FUNCTION IF EXISTS prevent_listed_asset_change();
DROP TRIGGER IF EXISTS trg_symbols_rules ON symbols;
DROP FUNCTION IF EXISTS enforce_symbol_rules();
ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_state_matches_filled_qty;
ALTER TABLE assets
    DROP CONSTRAINT IF EXISTS assets_valid_name,
    DROP CONSTRAINT IF EXISTS assets_valid_code;
