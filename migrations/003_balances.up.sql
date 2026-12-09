CREATE TABLE balances (
    account_id BIGINT NOT NULL
        REFERENCES accounts(id) ON DELETE RESTRICT,
    asset_id BIGINT NOT NULL
        REFERENCES assets(id) ON DELETE RESTRICT,
    available BIGINT NOT NULL DEFAULT 0
        CHECK (available >= 0),
    held BIGINT NOT NULL DEFAULT 0
        CHECK (held >= 0),
    last_seq BIGINT NOT NULL DEFAULT 0
        CHECK (last_seq >= 0),
    PRIMARY KEY (account_id, asset_id)
);

CREATE INDEX idx_balances_asset_id
    ON balances(asset_id);

CREATE FUNCTION enforce_user_balance_account()
RETURNS TRIGGER AS $$
DECLARE
    v_account_type VARCHAR(16);
BEGIN
    SELECT account_type
    INTO v_account_type
    FROM accounts
    WHERE id = NEW.account_id
    FOR SHARE;
    IF NOT FOUND OR v_account_type <> 'user' THEN
        RAISE EXCEPTION
            'balances can only belong to user accounts';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;


CREATE TRIGGER trg_balances_user_account
BEFORE INSERT OR UPDATE OF account_id
ON balances
FOR EACH ROW
EXECUTE FUNCTION enforce_user_balance_account();


CREATE FUNCTION prevent_account_type_change_with_balances()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.account_type <> 'user'
       AND OLD.account_type = 'user'
       AND EXISTS (
           SELECT 1
           FROM balances
           WHERE account_id = OLD.id
       )
    THEN
        RAISE EXCEPTION
            'cannot change account type while balance rows exist';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;


CREATE TRIGGER trg_prevent_account_type_change_with_balances
BEFORE UPDATE OF account_type
ON accounts
FOR EACH ROW
EXECUTE FUNCTION prevent_account_type_change_with_balances();
