-- Migration 004: Create trades

CREATE TABLE trades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    symbol_id UUID NOT NULL,
    taker_order_id UUID NOT NULL,
    maker_order_id UUID NOT NULL,
    taker_account_id UUID NOT NULL,
    maker_account_id UUID NOT NULL,
    price BIGINT NOT NULL,
    qty BIGINT NOT NULL,
    taker_side TEXT NOT NULL,
    ts TIMESTAMPTZ NOT NULL,
    taker_fee BIGINT NOT NULL,
    maker_fee BIGINT NOT NULL,
    CONSTRAINT trades_symbol_fk
        FOREIGN KEY (symbol_id)
        REFERENCES symbols(id),
    CONSTRAINT trades_taker_order_fk
        FOREIGN KEY (taker_order_id)
        REFERENCES orders(id),
    CONSTRAINT trades_maker_order_fk
        FOREIGN KEY (maker_order_id)
        REFERENCES orders(id),
    CONSTRAINT trades_taker_account_fk
        FOREIGN KEY (taker_account_id)
        REFERENCES accounts(id),
    CONSTRAINT trades_maker_account_fk
        FOREIGN KEY (maker_account_id)
        REFERENCES accounts(id),
    CONSTRAINT trades_different_orders
        CHECK (taker_order_id <> maker_order_id),
    CONSTRAINT trades_different_accounts
        CHECK (taker_account_id <> maker_account_id)
);
