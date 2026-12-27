ALTER TABLE ledger_entries
    ADD COLUMN entry_type VARCHAR(16) NOT NULL DEFAULT 'principal'
        CHECK (entry_type IN ('principal', 'fee'));

ALTER TABLE ledger_entries
    ADD CONSTRAINT ledger_entries_unique_line
        UNIQUE (tx_id, account_id, asset_id, entry_type);
