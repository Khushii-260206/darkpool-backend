ALTER TABLE ledger_transactions
    ADD COLUMN created_xid XID8;

CREATE FUNCTION stamp_ledger_transaction()
RETURNS TRIGGER AS $$
BEGIN
    NEW.created_xid := pg_current_xact_id();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_transactions_stamp
BEFORE INSERT ON ledger_transactions
FOR EACH ROW
EXECUTE FUNCTION stamp_ledger_transaction();

CREATE FUNCTION reject_sealed_ledger_entry()
RETURNS TRIGGER AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM ledger_transactions
        WHERE id = NEW.tx_id
          AND created_xid IS DISTINCT FROM pg_current_xact_id()
    ) THEN
        RAISE EXCEPTION
            'ledger transaction % is already committed', NEW.tx_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_entries_sealed
BEFORE INSERT ON ledger_entries
FOR EACH ROW
EXECUTE FUNCTION reject_sealed_ledger_entry();
