# ADR-0002: Units and Financial Representation

- **Status:** Accepted
- **Date:** 2026-12-17
- **Decision owners:** Darkpool maintainers

## Context

Darkpool requires deterministic financial calculations across its Go domain model, matching engine and PostgreSQL projections.

The system must use integer arithmetic for all financial values. Floating-point arithmetic is prohibited for prices, quantities, balances, fees and notional calculations.

The existing implementation has several inconsistencies:

- Go represents price bands in basis points, while PostgreSQL stores percentages.
- Go enums use numeric values, while PostgreSQL stores strings with inconsistent casing.
- Trade IDs are supplied to the matching engine, which derives subsequent IDs.
- The notional formula must be defined in terms of the raw-unit `Price` and `Quantity` types the code already uses.

This ADR establishes the canonical representation and ownership rules.

## Decision

### 1. Integer financial representation

All financial calculations use integers.

- Amounts are represented in the smallest units of their associated asset.
- Prices are integer units of the quote asset's smallest denomination, quoted per one whole base asset (10^base precision base units). A valid price is a positive multiple of the symbol's `tick_size`.
- Quantities are integer units of the base asset's smallest denomination. A valid quantity is a positive multiple of the symbol's `lot_size`, within `min_qty` and `max_qty`.
- `tick_size` and `lot_size` are granularity constraints expressed in those same raw units. They are not multipliers.
- PostgreSQL stores financial integer values using `BIGINT`.
- Go uses `int64` for values persisted as PostgreSQL `BIGINT`.
- Asset precision is limited to a maximum of 8 decimal places.
- Floating-point arithmetic is never used for financial calculations.

Asset-denominated values should use the domain `Amount` type wherever practical, preserving the associated asset alongside its integer units.

### 2. Notional calculation and overflow

Prices and quantities are stored as raw units (see section 1), so tick and lot sizes are not applied again. Trade notional is:

`quote_notional_units = price_units × qty_units / 10^base_precision`

where `price_units` is `Price.Units()`, `qty_units` is `Quantity.Units()`, and `base_precision` is the base asset's precision. The result is expressed in the quote asset's smallest units.

The product `price_units × qty_units` can exceed `int64`, so it is computed with a wider intermediate before division.

Notional is never rounded. A symbol is valid only if `tick_size × lot_size` is divisible by `10^base_precision`, so every on-tick price and on-lot quantity gives a whole number of quote units. The domain constructor and the `symbols` table both enforce this.

A limit order whose `price × quantity` notional does not fit the integer range is rejected when it is created. Every fill is at a resting limit price and no larger than that order, so no accepted trade can overflow.

All intermediate multiplications must be overflow-checked.

Use checked integer arithmetic, with a wider intermediate or `math/big.Int` where necessary. Reject calculations that cannot be represented safely in the supported financial integer range.

No silent overflow, truncation or floating-point conversion is permitted.

Fee calculations must also use integer arithmetic. Fee denomination, fee-rate rounding and settlement allocation will be finalized with the ledger and fee implementation in Phase 2.

### 3. Price-band representation

Basis points (BPS) are the canonical unit for price bands.

- Go: `PriceBandBPS uint32`.
- PostgreSQL: `price_band_bps INTEGER`.
- Valid range: `0–10,000`.
- 10,000 BPS represents 100%.
- 100 BPS represents 1%.

Go and PostgreSQL must use the same unit and range. Percentage-based decimal storage is not used.

### 3.1 Price-band enforcement

The matching engine validates every limit order against an explicit reference price supplied by the caller through `ExecutionMetadata.ReferencePrice`.

- `PriceBandBPS == 0` disables price-band enforcement.
- A non-zero price band requires a valid reference price.
- The reference price must belong to the same symbol as the incoming order.
- The caller is responsible for selecting and maintaining the freshness of the reference price.
- The engine does not derive a reference price from the last trade or order book.
- Market orders are exempt because they do not carry a limit price.

The permitted price range is inclusive:

- Lower bound: `reference_price × (10,000 - PriceBandBPS) / 10,000`
- Upper bound: `reference_price × (10,000 + PriceBandBPS) / 10,000`

Validation must use exact integer cross-multiplication without division:

- `order_price × 10,000 >= reference_price × (10,000 - PriceBandBPS)`
- `order_price × 10,000 <= reference_price × (10,000 + PriceBandBPS)`

All intermediate arithmetic must be overflow-safe. Floating-point arithmetic and rounding are prohibited.

Price-band validation occurs before matching or any order-book mutation. An out-of-band order is rejected without changing the incoming order or the book.

A price-band rejection consumes the command sequence number if the command reaches the matching engine, but consumes no trade IDs because no trades are produced.

### 3.2 Post-only order policy

Post-only orders must be limit orders with GTC time-in-force.

- Limit + GTC + post-only is valid.
- Limit + IOC/FOK + post-only is invalid.
- Market + post-only is invalid.
- Non-post-only orders retain their existing time-in-force rules.

The Go domain constructor enforces this policy before an order is created. PostgreSQL enforces the same invariant through the `orders_post_only_gtc` constraint.

### 4. Enum representation

Go domain enums remain typed numeric enums.

PostgreSQL stores their explicit string representations using constrained columns.

Canonical database string values use lowercase snake_case, including:

- Order sides: `buy`, `sell`
- Order types: `limit`, `market`
- Order statuses: `new`, `open`, `partially_filled`, `filled`, `canceled`, `rejected`, `expired`
- Time-in-force: `gtc`, `ioc`, `fok`
- Symbol statuses: `trading`, `halted`, `disabled`
- Account statuses: `active`, `suspended`, `closed`

Explicit conversion functions map Go enum values to database strings and back. Numeric enum values must never be persisted as an implicit database contract.

### 5. Order and trade ID ownership

The sequencer stamps every command with a sequence number, a timestamp and the next trade ID before the engine applies it. The engine takes all three as input and never reads a clock or a random source. Sequence numbers start at 1 and have no gaps; a rejected command still uses one.

An order's ID is the sequence number of the command that placed it, so clients do not choose order IDs and no ID is ever reused. Client order IDs remain the client's own reference.

#### Trade IDs

Trade ID allocation belongs to the command execution coordinator/sequencer, not PostgreSQL.

- The coordinator supplies the first trade ID to the matching engine.
- The matching engine derives subsequent IDs deterministically using `first_trade_id + trade_index`.
- Each trade in a command receives a unique trade index starting at zero.
- The pair `(sequence, trade_index)` uniquely identifies a trade within command ordering.
- PostgreSQL stores explicitly assigned trade IDs and must not independently allocate IDs for engine-generated trades.

This ensures deterministic replay and prevents competing ID allocation sources.

## Consequences

### Positive

- Consistent integer representation across Go and PostgreSQL.
- Deterministic financial calculations.
- Explicit overflow handling.
- Consistent price-band units.
- Stable enum mappings.
- Deterministic trade ID assignment and replay.
- No dependence on PostgreSQL identity allocation for engine-generated trades.

### Negative

- Integer arithmetic requires explicit scale definitions and conversion rules.
- Checked multiplication adds implementation complexity.
- Lowering maximum asset precision limits supported asset configurations.
- Enum mappings require explicit conversion and maintenance.
- Database migrations will need alignment with these decisions.

## Alternatives Considered

### Alternative 1: Floating-point financial calculations

- Description: Use floating-point values for prices, quantities and balances.
- Reason for rejection: Floating-point representation can introduce precision errors and nondeterministic financial results.

### Alternative 2: PostgreSQL NUMERIC for all financial values

- Description: Store financial values using arbitrary-precision decimal columns.
- Reason for rejection: The core engine is designed around integer arithmetic, deterministic replay and checked operations.

### Alternative 3: PostgreSQL-generated trade IDs

- Description: Let PostgreSQL identity columns allocate trade IDs.
- Reason for rejection: The matching engine needs deterministic IDs before persistence, including during replay.

## References

- ADR-0001: Project Scope and Non-Goals
- Darkpool domain models: `internal/domain`
- Matching engine: `internal/matching/engine.go`
- Symbol migration: `migrations/001_assets_and_symbols.up.sql`
- Orders and trades migration: `migrations/004_orders_and_trades.up.sql`
- Darkpool build guide: Domain Model and Invariants