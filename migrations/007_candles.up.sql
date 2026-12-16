CREATE TABLE candles (
    symbol_id BIGINT NOT NULL
        REFERENCES symbols(id) ON DELETE RESTRICT,
    interval VARCHAR(16) NOT NULL
        CHECK (interval IN ('1m', '5m', '15m', '1h', '4h', '1d')),
    open_ts TIMESTAMPTZ NOT NULL,
    open BIGINT NOT NULL CHECK (open > 0),
    high BIGINT NOT NULL CHECK (high > 0),
    low BIGINT NOT NULL CHECK (low > 0),
    close BIGINT NOT NULL CHECK (close > 0),
    volume BIGINT NOT NULL CHECK (volume >= 0),
    PRIMARY KEY (symbol_id, interval, open_ts),

    CONSTRAINT candles_valid_ohlc
        CHECK (
            high >= low
            AND high >= open
            AND high >= close
            AND low <= open
            AND low <= close
        )
);
