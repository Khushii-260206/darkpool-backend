package engine

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/ledger"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

type heldKey struct {
	account domain.AccountID
	asset   domain.Asset
}

func (r *conservationRun) assertNoNegativeBalances(step int) {
	r.t.Helper()
	for id := domain.AccountID(1); id <= 3; id++ {
		for _, asset := range []domain.Asset{r.usd, r.btc, r.eth} {
			balance, _ := r.engine.Balance(id, asset)
			if balance.Available().Units() < 0 || balance.Held().Units() < 0 {
				r.t.Fatalf("step %d: account %d %s = %d/%d", step, id, asset.Code(),
					balance.Available().Units(), balance.Held().Units())
			}
		}
		if fees := r.engine.CollectedFees(r.usd); fees < 0 {
			r.t.Fatalf("step %d: collected fees = %d", step, fees)
		}
	}
}

func (r *conservationRun) assertReservationsExact(step, lastID int) {
	r.t.Helper()
	held := map[heldKey]int64{}
	reservations := 0
	for id := domain.OrderID(1); id <= domain.OrderID(lastID); id++ {
		reservation, exists := r.engine.reserver.Reservation(id)
		if !exists {
			continue
		}
		reservations++
		order, resting := r.engine.Order(reservation.Symbol.Code(), id)
		if !resting {
			r.t.Fatalf("step %d: order %d is closed but still reserved", step, id)
		}
		asset, want := reservation.Symbol.BaseAsset(), order.RemainingQuantity
		if order.Side == domain.OrderSideBuy {
			notional := order.Price.Units() * order.RemainingQuantity
			asset = reservation.Symbol.QuoteAsset()
			want = notional + int64(math.Ceil(float64(notional*maxFeeBPS)/10_000))
		}
		if reservation.AccountID != order.AccountID || reservation.Amount.Asset() != asset ||
			reservation.Amount.Units() != want {
			r.t.Fatalf("step %d: order %d reserved %d %s for account %d, want %d %s for account %d",
				step, id, reservation.Amount.Units(), reservation.Amount.Asset().Code(), reservation.AccountID,
				want, asset.Code(), order.AccountID)
		}
		held[heldKey{order.AccountID, asset}] += want
	}

	resting := 0
	for _, symbol := range []domain.Symbol{r.symbol, r.other} {
		depth, err := r.engine.Depth(symbol.Code(), math.MaxInt32)
		if err != nil {
			r.t.Fatal(err)
		}
		for _, level := range append(depth.Bids, depth.Asks...) {
			resting += level.OrderCount
		}
	}
	if resting != reservations {
		r.t.Fatalf("step %d: %d resting orders and %d reservations", step, resting, reservations)
	}

	for id := domain.AccountID(1); id <= 3; id++ {
		for _, asset := range []domain.Asset{r.usd, r.btc, r.eth} {
			balance, _ := r.engine.Balance(id, asset)
			if balance.Held().Units() != held[heldKey{id, asset}] {
				r.t.Fatalf("step %d: account %d %s held %d, open orders need %d",
					step, id, asset.Code(), balance.Held().Units(), held[heldKey{id, asset}])
			}
		}
	}
}

func (r *conservationRun) assertTransactionsBalance(step int, transactions []ledger.Transaction) {
	r.t.Helper()
	type line struct {
		account   domain.AccountID
		asset     domain.Asset
		entryType ledger.EntryType
	}
	for _, transaction := range transactions {
		entries := transaction.Entries()
		if len(entries) < 2 {
			r.t.Fatalf("step %d: transaction has %d entries", step, len(entries))
		}
		sums := map[domain.Asset]int64{}
		seen := map[line]bool{}
		for _, entry := range entries {
			key := line{entry.AccountID(), entry.Asset(), entry.Type()}
			if entry.Delta() == 0 || seen[key] {
				r.t.Fatalf("step %d: empty or repeated entry %+v", step, entry)
			}
			seen[key] = true
			sums[entry.Asset()] += entry.Delta()
		}
		for asset, sum := range sums {
			if sum != 0 {
				r.t.Fatalf("step %d: transaction is off by %d %s", step, sum, asset.Code())
			}
		}
	}
}

func TestInvariantsOverRandomStreams(t *testing.T) {
	modes := map[string]matching.SelfTradePrevention{
		"cancel newest":  matching.SelfTradeCancelNewest,
		"cancel oldest":  matching.SelfTradeCancelOldest,
		"decrement both": matching.SelfTradeDecrementBoth,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			for seed := range uint64(6) {
				r := &conservationRun{
					harness:   newHarness(t, matching.WithSelfTradePrevention(mode)),
					random:    rand.New(rand.NewPCG(seed, 65+uint64(mode))),
					supply:    map[domain.Asset]int64{},
					owners:    map[domain.OrderID]domain.AccountID{},
					suspended: map[domain.AccountID]bool{},
				}
				transactions := 0
				const steps = 1_500
				for step := 1; step <= steps; step++ {
					switch action := r.random.IntN(20); {
					case action < 4 || step < 40:
						r.transfer(step)
					case action < 9:
						r.change(step)
					case action == 9:
						r.toggle(step)
					default:
						r.submit(step)
					}
					posted := r.engine.TakeTransactions()
					transactions += len(posted)
					r.assertTransactionsBalance(step, posted)
					r.assertNoNegativeBalances(step)
					r.assertReservationsExact(step, step)
				}
				if r.fills < 50 || transactions < 200 {
					t.Fatalf("seed %d: only %d fills and %d transactions", seed, r.fills, transactions)
				}

				for _, id := range r.open {
					if _, held := r.engine.reserver.Reservation(id); held {
						if _, err := r.engine.Cancel(context.Background(), id, r.owners[id]); err != nil {
							t.Fatal(err)
						}
					}
				}
				r.assertReservationsExact(steps+1, steps)
				for id := domain.AccountID(1); id <= 3; id++ {
					for _, asset := range []domain.Asset{r.usd, r.btc, r.eth} {
						if balance, _ := r.engine.Balance(id, asset); balance.Held().Units() != 0 {
							t.Fatalf("account %d still holds %d %s", id, balance.Held().Units(), asset.Code())
						}
					}
				}
			}
		})
	}
}
