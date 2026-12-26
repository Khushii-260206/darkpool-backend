ALTER TABLE trades
    DROP CONSTRAINT IF EXISTS trades_match_maker_order,
    DROP CONSTRAINT IF EXISTS trades_match_taker_order,
    DROP COLUMN IF EXISTS maker_side;

ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_trade_identity;
