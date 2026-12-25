DROP TRIGGER IF EXISTS trg_ledger_entries_balanced ON ledger_entries;
DROP TRIGGER IF EXISTS trg_ledger_transactions_balanced ON ledger_transactions;
DROP FUNCTION IF EXISTS check_ledger_entry();
DROP FUNCTION IF EXISTS check_ledger_transaction();
DROP FUNCTION IF EXISTS assert_ledger_transaction_balanced(BIGINT);
