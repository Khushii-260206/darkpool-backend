DROP TRIGGER IF EXISTS trg_ledger_entries_no_truncate ON ledger_entries;
DROP TRIGGER IF EXISTS trg_ledger_entries_append_only ON ledger_entries;
DROP TRIGGER IF EXISTS trg_ledger_transactions_no_truncate ON ledger_transactions;
DROP TRIGGER IF EXISTS trg_ledger_transactions_append_only ON ledger_transactions;
DROP FUNCTION IF EXISTS reject_ledger_change();
