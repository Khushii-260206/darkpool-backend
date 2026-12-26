# Matching Scenarios

Each table is enforced by a test. Run them with `go test ./internal/...`.

## Order type and time in force

The incoming order is for 500 units, a limit order is priced at 100 000, and there is at most one resting order. Buy and sell behave the same way. Test: `TestScenarioOrderTypeAndTIF`.

| Order | Empty book | Resting price does not cross | Rests 200 (partial) | Rests 500 (exact) | Rests 800 (deeper) |
|---|---|---|---|---|---|
| Limit GTC | rests | rests | fills 200, rests 300 | filled | filled |
| Limit IOC | cancelled | cancelled | fills 200, rest cancelled | filled | filled |
| Limit FOK | rejected | rejected | rejected | filled | filled |
| Limit GTC post-only | rests | rests | rejected | rejected | rejected |
| Market IOC | cancelled | filled | fills 200, rest cancelled | filled | filled |
| Market FOK | rejected | filled | rejected | filled | filled |

A market order has no price, so the "does not cross" column trades for it, at the resting price.

A rejected FOK order returns `INSUFFICIENT_LIQUIDITY` and a rejected post-only order returns `POST_ONLY_WOULD_TRADE`. Neither changes the book.

## Market, IOC and FOK behaviour

None of these orders ever rests on the book.

| Situation | Market IOC | Limit IOC | FOK |
|---|---|---|---|
| Empty book | cancelled, no error | cancelled, no error | rejected |
| Not enough quantity | fills what there is, rest cancelled | fills what there is, rest cancelled | rejected |
| Several price levels | takes them best price first | stops at its limit price | fills only if the whole quantity is within reach |

- A market order has no price limit and is not checked against the price band, so on a thin book it can trade far from the reference price.
- A market or IOC order that finds no liquidity is cancelled without an error or reject code.
- A rejected FOK order keeps the status `NEW` and changes nothing.

Tests: `TestImmediateOrdersSweepLevels` and `TestRandomImmediateOrdersMatchModel`, which compares 6 000 random books with a separate simple model.

### Own resting orders

The book holds 200 from another account, then 300 of the account's own, then 200 from another account. The incoming market order is for 600.

| Self-trade mode | IOC | FOK |
|---|---|---|
| Cancel newest | fills 200, returns `SELF_TRADE` | rejected |
| Cancel oldest | fills 400, own order cancelled | rejected |
| Decrement both | fills 300, own order used up | rejected |

Test: `TestImmediateOrdersAgainstOwnLiquidity`.

## Combinations that cannot be created

Test: `TestScenarioInvalidCombinations`.

| Combination | Error |
|---|---|
| Market GTC | market orders must use IOC or FOK |
| Market post-only, any time in force | post-only is only valid for limit orders |
| Limit IOC or FOK post-only | post-only orders must use GTC |

## Duplicate order IDs

Test: `TestScenarioDuplicateOrderIDs`.

- An order with the ID of a resting order is rejected with `DUPLICATE_ORDER`, on either side.
- The book only remembers resting orders, so it accepts the ID of a cancelled or filled order again. Rejecting reused IDs is left to the sequencer and idempotency work.

## Extreme values

Tests: `extreme_test.go`.

| Case | Result |
|---|---|
| Price or quantity of 1 | trades |
| Price or quantity of the largest int64 | trades |
| Price times quantity above the largest int64 | rejected with `NOTIONAL_TOO_LARGE` |
| Level total above the largest int64 | matching works, `Depth` returns `ErrDepthOverflow` |
| Price band check at the largest price | computed in 128 bits |
| Largest trade ID, sequence and fees | accepted |

## Corrupted book

These states cannot be produced by the engine. The tests damage the book on purpose to check that matching fails without a partial result. Test: `TestEngineOnCorruptedBook`.

| Damage | Matching |
|---|---|
| Cancelled order left resting | fails |
| Order missing from the ID index | fails |
| Order queued twice | fails |
| Queue entry that is not an order | fails |
| Missing price level | fails |
| Order on the wrong side | fails |

In every case no trade is returned, no order changes and `CheckInvariants` reports the damage.

## Known gap

Matching does not detect a crossed book. `OrderBook.AddOrder` accepts a bid at or above the best ask, and only `CheckInvariants` reports it. The engine never adds such an order. Test: `TestCrossedBookIsOnlyCaughtByTheInvariantCheck`.
