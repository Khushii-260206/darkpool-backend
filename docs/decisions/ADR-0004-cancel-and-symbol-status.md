# ADR-0004: Cancel and Symbol Status Commands

- **Status:** Accepted
- **Date:** 2026-12-26
- **Decision owners:** Darkpool maintainers

## Context

Resting orders must be cancellable, and a symbol must be haltable, while the matching worker is running. Both change what later commands do, so both must be ordered with order submissions.

## Decision

- Cancel and status changes go through the worker queue and take a sequence number from the sequencer.
- A cancel names the order and its account. An order that is unknown, already filled, already cancelled or owned by another account gives the same `ErrOrderNotOpen` (reject code `ORDER_NOT_FOUND`), so a retry is safe and does not reveal other accounts' orders.
- The engine holds the current status, starting from the book's symbol. While halted or disabled it rejects new orders with `ErrSymbolNotTrading` and still accepts cancels. Resting orders stay in the book.
- A book created for a symbol that is not trading cannot be switched to trading.
- A rejected command keeps its sequence number. A command that never reached the engine does not.

## Consequences

### Positive

- No direct access to the book is needed while the worker runs.
- The order of cancels, halts and submissions is recorded by sequence number.

### Negative

- A client cannot tell a filled order from an unknown one from the cancel error alone.

## Alternatives Considered

### Alternative 1: Keep closed orders to report why a cancel failed

- Description: Remember filled and cancelled order IDs in the book.
- Reason for rejection: Memory grows without bound. Order history belongs in the database projection.

### Alternative 2: Replace the book's symbol to halt it

- Description: Swap in a symbol value with the new status.
- Reason for rejection: Resting orders and prices carry the old symbol value and would no longer match it.

## References

- `internal/matching/commands.go`
- `internal/sequencer/commands.go`
