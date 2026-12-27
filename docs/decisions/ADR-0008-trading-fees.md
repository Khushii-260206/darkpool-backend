# ADR-0008: Trading Fees

- **Status:** Accepted
- **Date:** 2026-12-28
- **Decision owners:** Darkpool maintainers

## Context

Fees were flat amounts copied onto every trade of a command. An order that matched several resting orders paid the same fee each time, whatever the size of each trade.

## Decision

- Taker and maker rates are given in basis points, from 0 to 10000.
- The rates are part of each command's execution metadata, so a replay gives the same fees after rates change. Both rates come from the command that produces the trade.
- Each trade's fee is its notional times the rate divided by 10000, rounded down.
- Fees are paid in the quote asset.
- The fee account receives exactly the rounded fees, so it absorbs the rounding and no value is created or lost.
- A buyer's fee must not exceed the maximum fee rate that risk reserved against.

## Consequences

### Positive

- A fee never exceeds what was reserved, however many trades fill an order.

### Negative

- A trade whose fee is below one quote unit pays nothing.
- Rebates, which need negative rates, are not supported.

## Alternatives Considered

### Alternative 1: Round each fee up

- Description: Never charge less than the exact rate.
- Reason for rejection: An order filled in many trades could owe more than was reserved.

### Alternative 2: Rates fixed in the engine configuration

- Description: Set the rates when the engine is created.
- Reason for rejection: A replay would need to know when each rate changed.

## References

- `internal/domain/fee.go`
- `internal/matching/engine.go`
