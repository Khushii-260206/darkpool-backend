-- Migration 002: Create candles

CREATE TABLE candles (
    symbol_id UUID NOT NULL,
    interval TEXT NOT NULL,
    open_ts BIGINT NOT NULL,
    CONSTRAINT candles_symbol_fk
        FOREIGN KEY (symbol_id)
        REFERENCES symbols(id),
    CONSTRAINT candles_primary_key
        PRIMARY KEY (symbol_id, interval, open_ts)
);
