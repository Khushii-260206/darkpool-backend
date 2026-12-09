DROP TRIGGER IF EXISTS
    trg_prevent_account_type_change_with_balances
    ON accounts;
DROP FUNCTION IF EXISTS
    prevent_account_type_change_with_balances();
DROP TRIGGER IF EXISTS
    trg_balances_user_account
    ON balances;
DROP FUNCTION IF EXISTS
    enforce_user_balance_account();
DROP TABLE IF EXISTS balances;