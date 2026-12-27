ALTER TABLE ledger_entries
    DROP CONSTRAINT IF EXISTS ledger_entries_unique_line,
    DROP COLUMN IF EXISTS entry_type;
