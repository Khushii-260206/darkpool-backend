# Performance Journal

## 2026-12-26: price levels, order queue and memory reuse

### Problem

The [baseline](benchmarks.md) showed two costs that grew with the book:

- Price levels were kept in a sorted slice that was searched from the front, comparing a large `Price` value at every step.
- A price level was searched from the front to reject a duplicate ID and to find an order to cancel.

### Change

1. Price levels on each side are kept in an AVL tree keyed by price.
2. Each price level indexes its queue by order ID.
3. Orders, emptied price levels and tree nodes are reused instead of being allocated again. Each pool holds at most 1024 items.

### Result

Medians of 6 runs on the same machine (Apple M4, on battery), before and after. Command: `go test -run='^$' -bench=. -benchmem -count=6 ./internal/matching`.

| Operation | Time before | Time after | Allocations before | after | Bytes before | after |
|---|---|---|---|---|---|---|
| Rest an order, then cancel it | 2.0 µs | 1.8 µs | 4 | 2 | 640 | 96 |
| Rest a maker, then match it | 5.8 µs | 5.6 µs | 7 | 5 | 1760 | 1216 |
| The same through the worker queue | 8.5 µs | 8.3 µs | 13 | 11 | 2848 | 2304 |
| Reprice a resting order | 2.4 µs | 2.2 µs | 9 | 7 | 872 | 328 |
| Sweep 10 levels | 53.0 µs | 52.4 µs | 57 | 37 | 34864 | 29424 |
| Sweep 100 levels | 551 µs | 521 µs | 423 | 223 | 313335 | 258969 |
| Rest behind 10 price levels | 2.2 µs | 1.9 µs | 4 | 2 | 640 | 96 |
| Rest behind 100 price levels | 3.2 µs | 2.0 µs | 4 | 2 | 640 | 96 |
| Rest behind 1000 price levels | 13.8 µs | 2.0 µs | 4 | 2 | 640 | 96 |
| Rest behind 10000 price levels | 122 µs | 2.1 µs | 4 | 2 | 640 | 96 |
| Rest behind 10 orders at one price | 1.8 µs | 1.8 µs | 2 | 1 | 432 | 48 |
| Rest behind 100 orders at one price | 2.1 µs | 1.8 µs | 2 | 1 | 432 | 48 |
| Rest behind 1000 orders at one price | 6.0 µs | 1.8 µs | 2 | 1 | 432 | 48 |
| Rest behind 10000 orders at one price | 75.0 µs | 1.8 µs | 2 | 1 | 432 | 48 |

Latency of one matching order:

| | p50 | p99 | p99.9 |
|---|---|---|---|
| Before | 4.2 µs | 5.3 µs | 35.4 µs |
| After | 4.3 µs | 5.7 µs | 36.5 µs |

### What went wrong on the way

The first version had the tree and the queue index but reused only orders. Deep books were fast, but the common operations were 2% to 8% slower than the baseline with two more allocations, because every new price level built a new index and tree node. Reusing emptied levels and nodes removed that cost.

### What did not improve

- Matching a single level is about the same as before. Its cost is not in finding the level.
- Latency did not improve. p99 was slightly higher after the change, 5.7 µs against 5.3 µs.

### Trade-offs

- A tree is more code than a slice and is less friendly to the CPU cache.
- Pooled levels keep the memory of their index, so a book that once had very long queues keeps some of it.

### How correctness was checked

The existing tests, including the comparison with the reference matcher over 10 000 random sequences and the determinism replays, pass. `TestLevelTreeMatchesSortedSlice` checks the tree against a sorted slice, and `CheckInvariants` now also checks tree balance and the queue index.

### Next

Symbols, prices and quantities are still re-validated many times per command. That is a separate change, to be measured on its own.
