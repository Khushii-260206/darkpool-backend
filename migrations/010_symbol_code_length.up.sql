DROP TRIGGER trg_symbols_rules ON symbols;

ALTER TABLE symbols
    ALTER COLUMN code TYPE VARCHAR(33);

CREATE TRIGGER trg_symbols_rules
BEFORE INSERT OR UPDATE OF code, base_asset_id, quote_asset_id, tick_size, lot_size
ON symbols
FOR EACH ROW
EXECUTE FUNCTION enforce_symbol_rules();
