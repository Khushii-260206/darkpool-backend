ALTER TABLE assets
    ADD CONSTRAINT assets_valid_code
        CHECK (code ~ '^[A-Z0-9]{1,16}$'),
    ADD CONSTRAINT assets_valid_name
        CHECK (name <> '' AND name = BTRIM(name));

ALTER TABLE orders
    ADD CONSTRAINT orders_state_matches_filled_qty
        CHECK (
            (state IN ('new', 'open', 'rejected') AND filled_qty = 0)
            OR (state = 'partially_filled' AND filled_qty > 0 AND filled_qty < qty)
            OR (state = 'filled' AND filled_qty = qty)
            OR (state IN ('canceled', 'expired') AND filled_qty < qty)
        );

CREATE FUNCTION enforce_symbol_rules()
RETURNS TRIGGER AS $$
DECLARE
    v_base_code VARCHAR(16);
    v_base_decimals SMALLINT;
    v_quote_code VARCHAR(16);
BEGIN
    SELECT code, decimals
    INTO v_base_code, v_base_decimals
    FROM assets
    WHERE id = NEW.base_asset_id
    FOR SHARE;
    SELECT code
    INTO v_quote_code
    FROM assets
    WHERE id = NEW.quote_asset_id
    FOR SHARE;
    IF NEW.code <> v_base_code || '-' || v_quote_code THEN
        RAISE EXCEPTION
            'symbol code % does not match its assets', NEW.code
            USING ERRCODE = 'check_violation';
    END IF;
    IF MOD(
        NEW.tick_size::NUMERIC * NEW.lot_size::NUMERIC,
        POWER(10::NUMERIC, v_base_decimals)
    ) <> 0 THEN
        RAISE EXCEPTION
            'tick size times lot size must give a whole number of quote units'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_symbols_rules
BEFORE INSERT OR UPDATE OF code, base_asset_id, quote_asset_id, tick_size, lot_size
ON symbols
FOR EACH ROW
EXECUTE FUNCTION enforce_symbol_rules();

CREATE FUNCTION prevent_listed_asset_change()
RETURNS TRIGGER AS $$
BEGIN
    IF (NEW.code <> OLD.code OR NEW.decimals <> OLD.decimals)
       AND EXISTS (
           SELECT 1
           FROM symbols
           WHERE base_asset_id = OLD.id OR quote_asset_id = OLD.id
       )
    THEN
        RAISE EXCEPTION
            'cannot change code or decimals of a listed asset'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_assets_listed_change
BEFORE UPDATE OF code, decimals
ON assets
FOR EACH ROW
EXECUTE FUNCTION prevent_listed_asset_change();
