# ADR-0005: Amending Resting Orders

- **Status:** Accepted
- **Date:** 2026-12-26
- **Decision owners:** Darkpool maintainers

## Context

A client must be able to change the price or quantity of a resting order without cancelling it and submitting a new one. The change must not let an order jump the queue, and a rejected change must not cost the order its place.

## Decision

An amend names the order, its account, the new price and the new total quantity, including what has already been filled.

- The same price with the same or a lower quantity keeps queue priority. An unchanged amend does nothing, so a retry is safe.
- A price change or a higher quantity is a cancel followed by a new order: the order goes to the back of its price level, and if the new price crosses the book it matches as the taker.
- The order keeps its ID, client order ID and filled quantity.
- The new quantity must be above the filled quantity and within the symbol limits. To drop the remainder, cancel the order. An order that self-trade prevention has already reduced below the symbol minimum can still be repeated or reduced at the same price.
- A replacement is checked like a new order: symbol status, price band, post-only and self-trade prevention. If it is rejected, the resting order is left unchanged. The exception is cancel newest, where a self-trade cancels the amended order.
- While the symbol is halted or disabled, only amends that keep priority are accepted, because they can only reduce exposure.
- An order that is unknown, closed or owned by another account gives `ErrOrderNotOpen`. An invalid new quantity gives a quantity error or `INVALID_AMEND`.
- Amends go through the worker queue and take a sequence number from the sequencer.

## Consequences

### Positive

- Priority can only be kept by reducing risk.
- A failed amend has no side effects.

### Negative

- With cancel newest, an amend that crosses the account's own order cancels the amended order and returns `ErrSelfTrade`.
- `Amend` can return trades together with `ErrSelfTrade`, which callers must handle.

## Alternatives Considered

### Alternative 1: Give the replacement a new order ID

- Description: Close the old order and open a new one.
- Reason for rejection: Clients would have to track a second ID, and the filled quantity would be split across two orders.

### Alternative 2: Keep priority when the quantity goes up

- Description: Change the order in place for any quantity change.
- Reason for rejection: It lets a small early order grow ahead of orders that arrived after it.

## References

- `internal/matching/amend.go`
- `internal/orderbook/orderbook.go`
- ADR-0003: Self-Trade Prevention
- ADR-0004: Cancel and Symbol Status Commands
