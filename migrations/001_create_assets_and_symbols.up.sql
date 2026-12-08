-- Migration 001: Create assets and trading symbols

CREATE TABLE assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    decimals SMALLINT NOT NULL,
    CONSTRAINT assets_code_format
        CHECK (code ~ '^[A-Z0-9]+$'),
    CONSTRAINT assets_name_not_empty
        CHECK (length(trim(name)) > 0),
    CONSTRAINT assets_decimals_range
        CHECK (decimals BETWEEN 0 AND 18)
);

CREATE TABLE symbols (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) NOT NULL UNIQUE,
    base_asset_id UUID NOT NULL,
    quote_asset_id UUID NOT NULL,
    tick_size BIGINT NOT NULL,
    lot_size BIGINT NOT NULL,
    min_qty BIGINT NOT NULL,
    max_qty BIGINT NOT NULL,
    price_band_pct NUMERIC(10, 6) NOT NULL,
    status TEXT NOT NULL,
    CONSTRAINT symbols_base_asset_fk
        FOREIGN KEY (base_asset_id)
        REFERENCES assets(id),
    CONSTRAINT symbols_quote_asset_fk
        FOREIGN KEY (quote_asset_id)
        REFERENCES assets(id),
    CONSTRAINT symbols_different_assets
        CHECK (base_asset_id <> quote_asset_id),
    CONSTRAINT symbols_unique_asset_pair
        UNIQUE (base_asset_id, quote_asset_id),
    CONSTRAINT symbols_tick_size_positive
        CHECK (tick_size > 0),
    CONSTRAINT symbols_lot_size_positive
        CHECK (lot_size > 0),
    CONSTRAINT symbols_min_qty_positive
        CHECK (min_qty > 0),
    CONSTRAINT symbols_max_qty_valid
        CHECK (max_qty >= min_qty),
    CONSTRAINT symbols_price_band_non_negative
        CHECK (price_band_pct >= 0),
    CONSTRAINT symbols_code_not_empty
        CHECK (length(trim(code)) > 0),
    CONSTRAINT symbols_status_not_empty
        CHECK (length(trim(status)) > 0)
);

-- Index foreign-key columns for relationship lookups.
CREATE INDEX idx_symbols_quote_asset_id
    ON symbols(quote_asset_id);
