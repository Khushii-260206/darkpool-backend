CREATE FUNCTION assert_ledger_transaction_balanced(p_tx_id BIGINT)
RETURNS VOID AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM ledger_transactions WHERE id = p_tx_id) THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM ledger_entries WHERE tx_id = p_tx_id) THEN
        RAISE EXCEPTION
            'ledger transaction % has no entries', p_tx_id
            USING ERRCODE = 'check_violation';
    END IF;
    IF EXISTS (
        SELECT 1
        FROM ledger_entries
        WHERE tx_id = p_tx_id
        GROUP BY asset_id
        HAVING SUM(delta) <> 0
    ) THEN
        RAISE EXCEPTION
            'ledger transaction % is not balanced', p_tx_id
            USING ERRCODE = 'check_violation';
    END IF;
END;
$$ LANGUAGE plpgsql;

CREATE FUNCTION check_ledger_transaction()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM assert_ledger_transaction_balanced(NEW.id);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE FUNCTION check_ledger_entry()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        PERFORM assert_ledger_transaction_balanced(OLD.tx_id);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        PERFORM assert_ledger_transaction_balanced(NEW.tx_id);
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER trg_ledger_transactions_balanced
AFTER INSERT ON ledger_transactions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION check_ledger_transaction();

CREATE CONSTRAINT TRIGGER trg_ledger_entries_balanced
AFTER INSERT OR UPDATE OR DELETE ON ledger_entries
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION check_ledger_entry();
