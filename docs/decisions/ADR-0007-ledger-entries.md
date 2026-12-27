# ADR-0007: Ledger Entries

- **Status:** Accepted
- **Date:** 2026-12-28
- **Decision owners:** Darkpool maintainers

## Context

A ledger transaction holds several entries. A trade moves principal and a fee for the same account and asset, so the model must say whether those repeat or merge.

## Decision

- Each entry has a type: principal or fee.
- A transaction has at most one entry for each account, asset and entry type.
- Transactions and entries cannot be changed after they are built. A correction is a new transaction.

## Consequences

### Positive

- Fees stay visible as their own lines.
- The same line cannot be posted twice in one transaction.

### Negative

- Two movements of the same type for one account and asset must be added together before posting.

## Alternatives Considered

### Alternative 1: Any number of entries

- Description: Allow repeated lines.
- Reason for rejection: A line posted twice by mistake can still balance and go unnoticed.

### Alternative 2: One net entry per account and asset

- Description: Merge the fee into the principal amount.
- Reason for rejection: The fee paid could no longer be read from the ledger.

## References

- `internal/ledger`
- `migrations/014_ledger_entry_type.up.sql`
