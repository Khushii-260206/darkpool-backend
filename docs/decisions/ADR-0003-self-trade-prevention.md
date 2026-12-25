# ADR-0003: Self-Trade Prevention

- **Status:** Accepted
- **Date:** 2026-12-25
- **Decision owners:** Darkpool maintainers

## Context

An account must never trade with itself. A self-trade changes no ownership but reports volume and a price, which is wash trading. The engine needs one documented default for what happens when an incoming order reaches a resting order of the same account, including when it has already traded with other accounts.

## Decision

Self-trade prevention is configured per engine with `WithSelfTradePrevention`. The default, and currently the only mode, is **cancel newest** (`SelfTradeCancelNewest`).

When matching reaches a crossing resting order owned by the incoming order's account:

- Matching stops. The engine does not skip past that order to trade with orders behind it.
- The unfilled remainder of the incoming order is cancelled and never rests, whatever its time-in-force.
- The resting order is left unchanged and keeps its priority.
- Trades made before that point stand. `Process` returns them together with `ErrSelfTrade` (reject code `SELF_TRADE`), and the incoming order is `CANCELLED` with its filled quantity recording those trades.

Callers must therefore process the returned trades even when the error is `ErrSelfTrade`.

Two checks happen before matching and take precedence:

- A post-only order that would cross is rejected with `ErrPostOnlyWouldTrade`, even if the best resting order is its own.
- A fill-or-kill order that cannot fill completely before reaching its own order is rejected with `ErrInsufficientLiquidity`. Nothing trades and no order changes.

## Consequences

### Positive

- Resting orders are never changed by the account's own incoming order.
- The result is deterministic and needs no extra events for the resting side.

### Negative

- A result can be both a success (trades) and an error, which callers must handle.
- Liquidity behind the account's own order is not reached.

## Alternatives Considered

### Alternative 1: Cancel oldest

- Description: Cancel the resting order and continue matching.
- Reason for rejection: Not the default because it removes an order the client did not ask to cancel. It is planned as an additional mode.

### Alternative 2: Decrement both

- Description: Reduce both orders by the overlapping quantity without recording a trade.
- Reason for rejection: Not the default because it changes two orders and needs its own event reporting. It is planned as an additional mode.

### Alternative 3: Reject the whole incoming order

- Description: Reject the order with no trades if it would reach a resting order of the same account.
- Reason for rejection: It requires walking the book before matching every order and discards fills the client could legitimately get.

## References

- `internal/matching/engine.go`
- `internal/matching/self_trade.go`
- ADR-0002: Units and Financial Representation
