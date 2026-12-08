-- Migration 005: Create ledger transactions

CREATE TABLE ledger_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind TEXT NOT NULL,
    trade_id UUID UNIQUE,
    external_ref TEXT UNIQUE,
    CONSTRAINT ledger_transactions_trade_fk
        FOREIGN KEY (trade_id)
        REFERENCES trades(id),
    CONSTRAINT ledger_transactions_kind_valid
        CHECK (kind IN ('TRADE', 'DEPOSIT', 'WITHDRAWAL')),
    CONSTRAINT ledger_transactions_source_valid
        CHECK (
            (trade_id IS NOT NULL AND external_ref IS NULL)
            OR
            (trade_id IS NULL AND external_ref IS NOT NULL)
        )
);
