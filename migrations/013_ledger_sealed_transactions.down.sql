DROP TRIGGER IF EXISTS trg_ledger_entries_sealed ON ledger_entries;
DROP TRIGGER IF EXISTS trg_ledger_transactions_stamp ON ledger_transactions;
DROP FUNCTION IF EXISTS reject_sealed_ledger_entry();
DROP FUNCTION IF EXISTS stamp_ledger_transaction();
ALTER TABLE ledger_transactions
    DROP COLUMN IF EXISTS created_xid;
