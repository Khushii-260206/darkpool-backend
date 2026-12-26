ALTER TABLE orders
    ADD CONSTRAINT orders_trade_identity
        UNIQUE (id, symbol_id, account_id, side);

ALTER TABLE trades
    ADD COLUMN maker_side VARCHAR(8) NOT NULL
        GENERATED ALWAYS AS (
            CASE taker_side WHEN 'buy' THEN 'sell' ELSE 'buy' END
        ) STORED;

ALTER TABLE trades
    ADD CONSTRAINT trades_match_taker_order
        FOREIGN KEY (taker_order_id, symbol_id, taker_account_id, taker_side)
        REFERENCES orders (id, symbol_id, account_id, side),
    ADD CONSTRAINT trades_match_maker_order
        FOREIGN KEY (maker_order_id, symbol_id, maker_account_id, maker_side)
        REFERENCES orders (id, symbol_id, account_id, side);
