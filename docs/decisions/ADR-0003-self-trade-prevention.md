# ADR-0003: Self-Trade Prevention

- **Status:** Accepted
- **Date:** 2026-12-25
- **Decision owners:** Darkpool maintainers

## Context

An account must never trade with itself. A self-trade changes no ownership but reports volume and a price, which is wash trading. The engine needs one documented default for what happens when an incoming order reaches a resting order of the same account, including when it has already traded with other accounts.

## Decision

Self-trade prevention is configured per engine with `WithSelfTradePrevention`. The default is **cancel newest** (`SelfTradeCancelNewest`); **cancel oldest** (`SelfTradeCancelOldest`) or **decrement both** (`SelfTradeDecrementBoth`) can be selected instead.

### Cancel newest

When matching reaches a crossing resting order owned by the incoming order's account:

- Matching stops. The engine does not skip past that order to trade with orders behind it.
- The unfilled remainder of the incoming order is cancelled and never rests, whatever its time-in-force.
- The resting order is left unchanged and keeps its priority.
- Trades made before that point stand. `Process` returns them together with `ErrSelfTrade` (reject code `SELF_TRADE`), and the incoming order is `CANCELLED` with its filled quantity recording those trades.

Callers must therefore process the returned trades even when the error is `ErrSelfTrade`.

### Cancel oldest

When matching reaches a crossing resting order owned by the incoming order's account:

- The resting order is cancelled and leaves the book. No trade is recorded and `Process` reports no error for it.
- Matching continues with the next resting order.
- Only orders that matching actually reaches are cancelled. Own orders behind a complete fill, or priced beyond the limit, stay in the book.
- The incoming order then follows its time-in-force as usual, so a GTC remainder rests.
- Cancellations are applied together with the fills. If matching fails, none of them happen.

`ProcessDetailed` and `Amend` report each cancelled resting order in `Adjustments` with the quantity it released, so reserved balances can be freed.

### Decrement both

When matching reaches a crossing resting order owned by the incoming order's account, both orders are reduced by the smaller of their two remaining quantities. No trade is recorded.

- An order with nothing left after the reduction is cancelled. Its quantity is not reduced.
- An order with something left has its total quantity reduced. Its filled quantity is unchanged and a resting order keeps its priority.
- Matching continues while the incoming order has quantity left.
- The changes are applied together with the fills. If matching fails, none of them happen.

An order's quantity can therefore end up lower than the client submitted, and below the symbol minimum. `ProcessDetailed` and `Amend` report each reduced or cancelled resting order in `Adjustments`. `Process` returns only the trades.

### Checks before matching

- In all modes, a post-only order that would cross is rejected with `ErrPostOnlyWouldTrade`, even if the best resting order is its own.
- A fill-or-kill order that cannot fill completely is rejected with `ErrInsufficientLiquidity`. Nothing trades and no order changes. Cancel newest and decrement both count only the liquidity ahead of the account's own order; cancel oldest counts all other accounts' liquidity within the limit.

## Consequences

### Positive

- With the default, resting orders are never changed by the account's own incoming order.
- All modes are deterministic.

### Negative

- A result can be both a success (trades) and an error, which callers must handle.
- With the default, liquidity behind the account's own order is not reached.

## Alternatives Considered

### Alternative 1: Cancel oldest

- Description: Cancel the resting order and continue matching.
- Reason for rejection: Not the default because it removes an order the client did not ask to cancel. It is available as an option.

### Alternative 2: Decrement both

- Description: Reduce both orders by the overlapping quantity without recording a trade.
- Reason for rejection: Not the default because it changes two orders and needs its own event reporting. It is available as an option.

### Alternative 3: Reject the whole incoming order

- Description: Reject the order with no trades if it would reach a resting order of the same account.
- Reason for rejection: It requires walking the book before matching every order and discards fills the client could legitimately get.

## References

- `internal/matching/engine.go`
- `internal/matching/self_trade.go`
- ADR-0002: Units and Financial Representation
