# ADR-0006: Market Buy Reservation

- **Status:** Accepted
- **Date:** 2026-12-27
- **Decision owners:** Darkpool maintainers

## Context

Funds must be reserved before an order reaches the book. A market buy has no price, so there is no amount to reserve.

## Decision

A market buy carries a max price, the highest price the buyer accepts.

- Risk reserves max price times quantity, plus the maximum fee, and rejects a market buy without a max price.
- The engine never matches the order above its max price. Fill-or-kill counts only liquidity at or below it.
- Quantity still unfilled at the max price is canceled, as for any market order.
- The max price is not a limit price. The order never rests, and price bands do not apply to it.
- The engine itself does not require a max price. Requiring one is a risk rule.

## Consequences

### Positive

- A fill can never cost more than the reservation.
- The order keeps a fixed quantity, so matching stops on quantity and price only.

### Negative

- The buyer must hold funds for the worst case, even when the fills are cheaper.
- The orders table has no max price column yet. Persisting orders needs a migration.

## Alternatives Considered

### Alternative 1: Quote budget

- Description: The buyer names the most they will spend and that amount is held.
- Reason for rejection: The engine would have to stop matching on amount spent and round the last fill to a lot.

## References

- `internal/domain/order_max_price.go`
- `internal/risk/reservation.go`
