# Matching Benchmarks

Measured on 2026-12-26 at commit `ca314e9` plus the benchmark file, before any performance work. Later results are in the [performance journal](perf-journal.md).

## Hardware and software

| Item | Value |
|---|---|
| Machine | MacBook Air, Apple M4, 10 cores, 16 GB |
| Power | battery |
| OS | macOS 27.3.1 |
| Go | 1.27.5 darwin/arm64 |

## How to run

```bash
go test -run='^$' -bench=. -benchmem -count=6 ./internal/matching
```

Every number below is the median of 6 runs. All runs use one book and one goroutine submitting commands. There is no network, disk or database.

## Throughput and allocations

One operation is the whole sequence in the first column. "Commands" is how many engine commands it contains.

| Operation | Commands | Time per operation | Commands per second | Bytes per operation | Allocations per operation |
|---|---|---|---|---|---|
| Rest an order, then cancel it | 2 | 2.0 µs | 997000 | 640 | 4 |
| Rest a maker, then match it | 2 | 5.9 µs | 341000 | 1760 | 7 |
| The same through the worker queue | 2 | 8.7 µs | 229000 | 2848 | 13 |
| Reprice a resting order | 1 | 2.4 µs | 420000 | 872 | 9 |
| Rest 1 maker, sweep 1 level | 2 | 5.8 µs | 344000 | 1760 | 7 |
| Rest 10 makers, sweep 10 levels | 11 | 53.6 µs | 205000 | 34864 | 57 |
| Rest 100 makers, sweep 100 levels | 101 | 556 µs | 182000 | 313335 | 423 |

## Latency

Time of one matching order against one resting order, with 200 other orders in the book. Each sample includes the cost of reading the clock.

| p50 | p99 | p99.9 |
|---|---|---|
| 4.3 µs | 5.5 µs | 34.3 µs |

## Cost of a deeper book

Rest one order and cancel it again. This is the baseline for replacing the sorted price levels.

| Price levels ahead | Time |
|---|---|
| 10 | 2.2 µs |
| 100 | 3.2 µs |
| 1000 | 14.0 µs |
| 10000 | 122 µs |

| Orders already at the same price | Time |
|---|---|
| 10 | 1.8 µs |
| 100 | 2.2 µs |
| 1000 | 6.0 µs |
| 10000 | 74.8 µs |

Both grow with the book:

- A new price level is found by walking the sorted slice, and removed the same way.
- Adding an order to a price level walks the queue to reject a duplicate ID, and cancelling walks it to find the order.

## Observations

- Symbols, prices and quantities are re-validated many times per command. One `Symbol.IsValid` call takes about 90 ns and one `NewPrice` about 107 ns on this machine. This is a likely large part of the per-command time, but it has not been measured command by command.
- Setting `GOGC=off` did not change the time per operation in a separate 3-run check, so garbage collection does not explain the averages. It did affect p99.9 latency.

## Limits

These are single-machine numbers on battery power. Compare them only with runs on the same machine under the same conditions. They say nothing about end-to-end throughput, which will include the log, the database and the API.
