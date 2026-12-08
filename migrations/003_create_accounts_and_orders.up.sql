-- Migration 003: Create accounts and orders

CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT accounts_status_valid
        CHECK (status IN ('ACTIVE', 'SUSPENDED', 'CLOSED'))
);

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL,
    symbol_id UUID NOT NULL,
    client_order_id TEXT NOT NULL,
    side TEXT NOT NULL,
    type TEXT NOT NULL,
    tif TEXT NOT NULL,
    price BIGINT,
    qty BIGINT NOT NULL,
    filled_qty BIGINT NOT NULL DEFAULT 0,
    state TEXT NOT NULL,
    post_only BOOLEAN NOT NULL DEFAULT FALSE,
    CONSTRAINT orders_account_fk
        FOREIGN KEY (account_id)
        REFERENCES accounts(id),
    CONSTRAINT orders_symbol_fk
        FOREIGN KEY (symbol_id)
        REFERENCES symbols(id),
    CONSTRAINT orders_account_client_order_unique
        UNIQUE (account_id, client_order_id),
    CONSTRAINT orders_fill_bounds
        CHECK (filled_qty >= 0 AND filled_qty <= qty)
);
