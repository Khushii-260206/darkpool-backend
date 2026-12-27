BEGIN;

CREATE FUNCTION pg_temp.expect_error(p_statement TEXT, p_state TEXT)
RETURNS VOID AS $$
DECLARE
    v_state TEXT;
BEGIN
    BEGIN
        EXECUTE p_statement;
        SET CONSTRAINTS ALL IMMEDIATE;
    EXCEPTION WHEN OTHERS THEN
        v_state := SQLSTATE;
    END;
    SET CONSTRAINTS ALL DEFERRED;
    IF v_state IS DISTINCT FROM p_state THEN
        RAISE EXCEPTION 'expected SQLSTATE %, got % for: %', p_state, COALESCE(v_state, 'success'), p_statement;
    END IF;
END;
$$ LANGUAGE plpgsql;

INSERT INTO assets (id, code, name, decimals) VALUES
    (1, 'BTC', 'Bitcoin', 8),
    (2, 'USD', 'US Dollar', 2);
INSERT INTO symbols (id, code, base_asset_id, quote_asset_id, tick_size, lot_size, min_qty, max_qty)
    VALUES (1, 'BTC-USD', 1, 2, 100, 1000000, 1000000, 100000000);
INSERT INTO accounts (id, account_type) VALUES (1, 'user'), (2, 'world'), (3, 'fee');
INSERT INTO balances (account_id, asset_id, available) VALUES (1, 2, 100);

INSERT INTO ledger_transactions (id, kind, external_ref, seq, ts)
    VALUES (1, 'deposit', 'check-1', 1, NOW());
INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta)
    VALUES (1, 1, 2, 100), (1, 2, 2, -100);
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;

SELECT pg_temp.expect_error('UPDATE ledger_entries SET delta = delta * 2 WHERE tx_id = 1', '23001');
SELECT pg_temp.expect_error('DELETE FROM ledger_entries WHERE tx_id = 1', '23001');
SELECT pg_temp.expect_error('UPDATE ledger_transactions SET seq = 2 WHERE id = 1', '23001');
SELECT pg_temp.expect_error('DELETE FROM ledger_transactions WHERE id = 1', '23001');
SELECT pg_temp.expect_error('TRUNCATE ledger_entries', '23001');
SELECT pg_temp.expect_error('TRUNCATE ledger_transactions CASCADE', '23001');
SELECT pg_temp.expect_error('INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta, entry_type) VALUES (1, 1, 2, 5, ''fee'')', '23514');
SELECT pg_temp.expect_error('INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta) VALUES (1, 1, 2, 5)', '23505');
SELECT pg_temp.expect_error('INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta, entry_type) VALUES (1, 1, 2, 5, ''other'')', '23514');
SELECT pg_temp.expect_error('INSERT INTO ledger_transactions (id, kind, external_ref, seq, ts) VALUES (2, ''deposit'', ''check-2'', 2, NOW())', '23514');
SELECT pg_temp.expect_error('INSERT INTO balances (account_id, asset_id) VALUES (2, 2)', 'P0001');
SELECT pg_temp.expect_error('UPDATE balances SET available = -1', '23514');
SELECT pg_temp.expect_error('UPDATE accounts SET account_type = ''fee'' WHERE id = 1', 'P0001');
SELECT pg_temp.expect_error('UPDATE assets SET decimals = 6 WHERE id = 1', '23514');
SELECT pg_temp.expect_error('UPDATE symbols SET code = ''ETH-USD'' WHERE id = 1', '23514');
SELECT pg_temp.expect_error('UPDATE symbols SET tick_size = 1, lot_size = 1, min_qty = 1, max_qty = 10 WHERE id = 1', '23514');
SELECT pg_temp.expect_error('INSERT INTO orders (account_id, symbol_id, client_order_id, seq_created, side, type, tif, qty, state) VALUES (1, 1, ''a'', 1, ''buy'', ''market'', ''gtc'', 1, ''new'')', '23514');
SELECT pg_temp.expect_error('INSERT INTO orders (account_id, symbol_id, client_order_id, seq_created, side, type, tif, price, qty, state) VALUES (1, 1, ''b'', 1, ''buy'', ''limit'', ''gtc'', 100, 10, ''filled'')', '23514');

INSERT INTO assets (id, code, name, decimals) VALUES (3, 'ETH', 'Ether', 8);
INSERT INTO symbols (id, code, base_asset_id, quote_asset_id, tick_size, lot_size, min_qty, max_qty)
    VALUES (2, 'ETH-USD', 3, 2, 100, 1000000, 1000000, 100000000);
INSERT INTO accounts (id, account_type) VALUES (4, 'user');
INSERT INTO orders (id, account_id, symbol_id, client_order_id, seq_created, side, type, tif, price, qty, state) VALUES
    (1, 1, 1, 'taker', 1, 'buy', 'limit', 'gtc', 100, 1000000, 'open'),
    (2, 4, 1, 'maker', 2, 'sell', 'limit', 'gtc', 100, 1000000, 'open'),
    (3, 4, 1, 'same-side', 3, 'buy', 'limit', 'gtc', 100, 1000000, 'open');
INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts)
    VALUES (1, 1, 1, 2, 1, 4, 1, 0, 100, 1000000, 'buy', NOW());

SELECT pg_temp.expect_error('INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts) VALUES (2, 1, 1, 2, 4, 1, 2, 0, 100, 1000000, ''buy'', NOW())', '23503');
SELECT pg_temp.expect_error('INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts) VALUES (3, 1, 1, 2, 1, 2, 3, 0, 100, 1000000, ''buy'', NOW())', '23503');
SELECT pg_temp.expect_error('INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts) VALUES (4, 2, 1, 2, 1, 4, 4, 0, 100, 1000000, ''buy'', NOW())', '23503');
SELECT pg_temp.expect_error('INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts) VALUES (5, 1, 1, 2, 1, 4, 5, 0, 100, 1000000, ''sell'', NOW())', '23503');
SELECT pg_temp.expect_error('INSERT INTO trades (id, symbol_id, taker_order_id, maker_order_id, taker_account_id, maker_account_id, seq, trade_index, price, qty, taker_side, ts) VALUES (6, 1, 1, 3, 1, 4, 6, 0, 100, 1000000, ''buy'', NOW())', '23503');
SELECT pg_temp.expect_error('UPDATE orders SET account_id = 4 WHERE id = 1', '23503');
SELECT pg_temp.expect_error('UPDATE orders SET side = ''sell'' WHERE id = 1', '23503');
SELECT pg_temp.expect_error('UPDATE orders SET symbol_id = 2 WHERE id = 2', '23503');

ROLLBACK;

INSERT INTO assets (id, code, name, decimals) VALUES (1, 'USD', 'US Dollar', 2);
INSERT INTO accounts (id, account_type) VALUES (1, 'user'), (2, 'world');

BEGIN;
INSERT INTO ledger_transactions (id, kind, external_ref, seq, ts)
    VALUES (1, 'deposit', 'sealed-1', 1, NOW());
SAVEPOINT entries;
INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta)
    VALUES (1, 1, 1, 100), (1, 2, 1, -100);
RELEASE SAVEPOINT entries;
COMMIT;

DO $$
BEGIN
    INSERT INTO ledger_entries (tx_id, account_id, asset_id, delta)
        VALUES (1, 1, 1, 500), (1, 2, 1, -500);
    RAISE EXCEPTION 'a committed ledger transaction accepted new entries';
EXCEPTION WHEN restrict_violation THEN
    NULL;
END;
$$;
