CREATE FUNCTION reject_ledger_change()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION
        '% is append-only: % is not allowed', TG_TABLE_NAME, TG_OP
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_transactions_append_only
BEFORE UPDATE OR DELETE ON ledger_transactions
FOR EACH ROW
EXECUTE FUNCTION reject_ledger_change();

CREATE TRIGGER trg_ledger_transactions_no_truncate
BEFORE TRUNCATE ON ledger_transactions
FOR EACH STATEMENT
EXECUTE FUNCTION reject_ledger_change();

CREATE TRIGGER trg_ledger_entries_append_only
BEFORE UPDATE OR DELETE ON ledger_entries
FOR EACH ROW
EXECUTE FUNCTION reject_ledger_change();

CREATE TRIGGER trg_ledger_entries_no_truncate
BEFORE TRUNCATE ON ledger_entries
FOR EACH STATEMENT
EXECUTE FUNCTION reject_ledger_change();
