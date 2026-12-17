# ADR-0001: Project Scope and Non-Goals

- **Status:** Accepted
- **Date:** 2026-12-17
- **Decision owners:** Darkpool maintainers

## Context

Darkpool is a learning-grade backend project designed to explore the engineering principles behind a centralized spot exchange.

The project provides an opportunity to study and implement financial domain modelling, order matching, ledger accounting, persistence, recovery, APIs, and market data systems using Go and PostgreSQL.

Building an exchange backend involves correctness requirements that go beyond ordinary CRUD applications. Financial calculations must be precise, order execution must be deterministic, and account balances must remain consistent.

The project therefore needs a clearly defined scope, explicit assumptions, and boundaries to prevent unnecessary complexity and misleading production-readiness claims.

## Decision

Darkpool will be developed as a learning-grade, single-venue spot exchange backend.

### In Scope

The intended project scope includes:

- **Trading:** Limit and market orders, supported time-in-force policies, post-only orders, cancellation, and order lifecycle management.
- **Matching:** Deterministic order matching with price-time priority and trade execution at the resting order's price.
- **Risk and accounts:** Account management, balance validation, and funds reservation.
- **Ledger:** Double-entry accounting with balanced transactions.
- **Durability:** Write-ahead logging, snapshots, crash recovery, and deterministic replay.
- **API:** Authenticated endpoints and idempotent request handling.
- **Persistence:** PostgreSQL projections and reconciliation.
- **Market data:** Order book updates, trades, and candlestick data.
- **Operations:** Testing, observability, and operational tooling.

These are project goals, not a claim that all capabilities are currently implemented.

### Assumptions

- The exchange operates as a single venue.
- The matching engine has a deterministic execution model.
- Financial values use integer representations rather than floating-point arithmetic.
- Correctness and recoverability take priority over premature performance optimization.
- PostgreSQL is used for durable application data and read-side projections.
- The project is intended for educational and engineering practice.

### Non-Goals

Darkpool will not attempt to implement:

- Margin trading or leverage.
- Derivatives, futures, or options.
- FIX protocol support.
- Regulatory compliance or licensing.
- Real KYC/AML workflows.
- Real-money custody or production financial services.
- Multi-datacenter consensus or distributed matching.
- Microsecond-level latency optimization.

## Consequences

### Positive

- A clearly defined scope prevents unnecessary feature expansion.
- The project can focus on correctness, deterministic behaviour, and financial consistency.
- Future architecture decisions can be documented independently through additional ADRs.
- The distinction between implemented features and planned capabilities remains explicit.

### Negative

- The project will not cover every feature found in a commercial exchange.
- Some production-scale infrastructure and operational concerns will remain outside the scope.
- The learning-grade design may require substantial changes before it could be adapted to production use.

## Alternatives Considered

### Alternative 1: Build a production-grade exchange

- Description: Attempt to implement a fully production-ready exchange with regulatory, operational, security, and scaling requirements.
- Reason for rejection: This would introduce substantial complexity beyond the project's educational objectives and available scope.

### Alternative 2: Build a basic CRUD trading application

- Description: Implement simple order and trade APIs backed directly by a database.
- Reason for rejection: This would not provide sufficient depth in deterministic matching, financial correctness, ledger accounting, and recovery.

## References

- ADR template: `docs/decisions/ADR_TEMPLATE.md`
- Future architecture and design decisions will be documented in subsequent ADRs.
