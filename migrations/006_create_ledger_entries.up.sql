-- Migration 006: Create ledger entries

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tx_id UUID NOT NULL,
    account_id UUID NOT NULL,
    asset_id UUID NOT NULL,
    delta BIGINT NOT NULL,
    CONSTRAINT ledger_entries_transaction_fk
        FOREIGN KEY (tx_id)
        REFERENCES ledger_transactions(id),
    CONSTRAINT ledger_entries_account_fk
        FOREIGN KEY (account_id)
        REFERENCES accounts(id),
    CONSTRAINT ledger_entries_asset_fk
        FOREIGN KEY (asset_id)
        REFERENCES assets(id),
    CONSTRAINT ledger_entries_delta_nonzero
        CHECK (delta <> 0)
);
