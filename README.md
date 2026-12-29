# Darkpool

Darkpool is a learning-grade backend implementation of a centralized, single-venue spot exchange, written in Go.

The project explores the engineering principles behind exchange systems, including financial domain modelling, order matching, order book management, ledger accounting, durability, and market data.

> **Disclaimer:** Darkpool is an educational project. It is not production-ready, regulated, or suitable for real-money trading or custody.

## Project Status

The project is under active development. Not every planned capability is implemented yet.

### Implemented

- Core financial domain types and their unit tests.
- Available and held balance operations for user accounts.
- In-memory deposits and withdrawals, idempotent by external reference.
- Fund reservation for limit buy orders, including the maximum fee, and for sell orders. Market buys need a max price.
- Release of reserved funds for canceled, expired and rejected orders.
- Reservation updates for fills, price improvement and resized orders.
- Per-trade maker and taker fees in basis points.
- Immutable double-entry ledger transactions that must balance to zero per asset.
- Trade settlement postings with separate fee entries.
- Deposit and withdrawal postings against the world account.
- An engine that reserves, matches and settles each command as one unit across symbols.
- Versioned, serializable command types, with a strict codec for commands and events.
- A single-writer loop that applies commands one at a time from a bounded queue.
- Numbered events for accepted and rejected commands, trades, cancellations and balance changes.
- Order book and price-level management.
- Matching engine and worker with limit and market orders, GTC, IOC, FOK and post-only.
- Self-trade prevention, order cancel and amend, symbol halt and price bands.
- Sequencer for command sequence numbers and trade ID allocation.
- PostgreSQL migration files covering assets, symbols, accounts, balances, orders, trades, ledger, reconciliation, and candles.
- Order book depth snapshots and invariant checks.
- Go formatting, linting, test and benchmark tooling.
- GitHub Actions and GitLab CI pipelines.

### Planned

- Risk checks and funds reservation.
- Double-entry ledger integration.
- Write-ahead logging, snapshots, and crash recovery.
- Authenticated and idempotent APIs.
- PostgreSQL read-side projections and reconciliation.
- WebSocket market data.
- Observability and operational tooling.

## Technology Stack

| Technology | Purpose |
|---|---|
| Go 1.27.4 | Backend implementation |
| PostgreSQL | Planned durable storage and projections |
| SQL | Database schema and migrations |
| GitHub Actions / GitLab CI | Continuous integration |
| golangci-lint | Static analysis and linting |

## Project Structure

```text
.
├── cmd/
│   └── darkpool/       # Application entry point
├── deploy/
│   └── compose/        # Local development services
├── docs/
│   └── decisions/      # Architecture Decision Records
├── scripts/            # Migration checks
├── internal/
│   ├── account/        # Balances, deposits and withdrawals
│   ├── domain/         # Core financial domain types
│   ├── engine/         # Risk, matching and settlement as one step
│   ├── ledger/         # Double-entry model
│   ├── matching/       # Matching engine and worker
│   ├── orderbook/      # Order book and price levels
│   ├── risk/           # Pre-trade fund reservation
│   └── sequencer/      # Command sequence and trade ID allocation
├── migrations/         # PostgreSQL migration files
├── .github/
│   └── workflows/      # CI workflows
├── .githooks/          # Git hooks
├── .golangci.yml       # Linter configuration
├── Makefile
└── go.mod
```

## Getting Started

### Prerequisites

- Go 1.27.4
- Git
- golangci-lint v2 (for linting)

### Clone the Repository

```bash
git clone https://gitlab.com/Khushii_260206/darkpool-backend.git
cd darkpool-backend
```

### Enable Git Hooks

The pre-commit hook (formatting and lint checks) is not active on a fresh clone. Enable it once with:

```bash
git config core.hooksPath .githooks
```

### Download Dependencies

```bash
go mod download
```

### Build

```bash
go build ./...
```

### Run Tests

```bash
go test ./...
```

### Run Tests with Race Detector

```bash
go test -race ./...
```

## Development Commands

The Makefile provides shortcuts for common development tasks.

| Command | Description |
|---|---|
| `make build` | Build all packages |
| `make test` | Run all tests |
| `make race` | Run tests with the race detector |
| `make lint` | Run go vet and golangci-lint |
| `make fmt` | Format Go source files |
| `make hooks` | Enable the repository Git hooks |
| `make cover` | Generate and display test coverage |
| `make bench` | Run benchmarks |
| `make check-migrations` | Apply, roll back and test the migrations on an empty database |
| `make up` | Start the local PostgreSQL container |
| `make down` | Stop the local PostgreSQL container |

`make up` needs a running Docker daemon. The default credentials are for local development only and can be overridden with `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` and `POSTGRES_PORT`. Migrations are not applied automatically.

`make check-migrations` needs `psql` and a `DATABASE_URL` that points to an empty database. It removes the schema again when it finishes, so never point it at a database you want to keep.

Matching scenarios, benchmark results and the performance journal are in [docs](docs).

## Engineering Principles

Darkpool is being developed around the following principles:

- **Determinism:** Matching decisions should be reproducible.
- **Financial correctness:** Financial values use integer representations, not floating-point arithmetic.
- **Consistency:** Account and ledger operations must preserve financial invariants.
- **Durability:** Acknowledged commands must be recoverable through the planned durability design.
- **Testability:** Core business logic should be independently testable.
- **Separation of concerns:** The matching engine should remain independent of database access.

## Architecture Decision Records

Architecture decisions are documented separately to preserve their context, rationale, and trade-offs.

| ADR | Decision |
|---|---|
| [ADR-0001: Project Scope and Non-Goals](docs/decisions/ADR-0001-project-scope-and-non-goals.md) | Defines project scope, assumptions, and non-goals |
| [ADR-0002: Units and Financial Representation](docs/decisions/ADR-0002-units-and-financial-representation.md) | Defines integer units, price bands, enum storage and trade ID ownership |
| [ADR-0003: Self-Trade Prevention](docs/decisions/ADR-0003-self-trade-prevention.md) | Defines the self-trade prevention modes, the default and how earlier fills are reported |
| [ADR-0004: Cancel and Symbol Status](docs/decisions/ADR-0004-cancel-and-symbol-status.md) | Defines sequenced cancel, halt and resume |
| [ADR-0005: Amend](docs/decisions/ADR-0005-amend.md) | Defines when an amended order keeps its queue priority |
| [ADR-0006: Market Buy Reservation](docs/decisions/ADR-0006-market-buy-reservation.md) | Defines the max price a market buy reserves against |
| [ADR-0007: Ledger Entries](docs/decisions/ADR-0007-ledger-entries.md) | Defines entry types and which entries may repeat |
| [ADR-0008: Trading Fees](docs/decisions/ADR-0008-trading-fees.md) | Defines fee rates, rounding and the fee asset |

The [ADR template](docs/decisions/ADR_TEMPLATE.md) is used for future decisions.

## Limitations

Darkpool is a work in progress.

- The application is not yet a complete exchange server.
- API and authentication workflows are not yet implemented.
- WAL-based durability and crash recovery are planned.
- PostgreSQL migrations exist, but complete runtime persistence integration is not yet implemented.
- Production security, regulatory compliance, and real-money custody are out of scope.

Do not use this project to process real financial transactions.

## License

License information will be added separately.
