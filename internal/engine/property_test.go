package engine

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/ledger"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

func TestFundsStayExactOverRandomCommands(t *testing.T) {
	modes := map[string]matching.SelfTradePrevention{
		"cancel newest":  matching.SelfTradeCancelNewest,
		"cancel oldest":  matching.SelfTradeCancelOldest,
		"decrement both": matching.SelfTradeDecrementBoth,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			for seed := range uint64(5) {
				runRandomCommands(t, rand.New(rand.NewPCG(seed, uint64(mode))), mode)
			}
		})
	}
}

func runRandomCommands(t *testing.T, random *rand.Rand, mode matching.SelfTradePrevention) {
	h := newHarness(t, matching.WithSelfTradePrevention(mode))
	ctx := context.Background()
	symbols := []domain.Symbol{h.symbol, h.other}
	assets := []domain.Asset{h.usd, h.btc, h.eth}
	for id := domain.AccountID(1); id <= 3; id++ {
		h.deposit(id, h.usd, 200_000)
		h.deposit(id, h.btc, 500)
		h.deposit(id, h.eth, 500)
	}
	ledgerBalances := map[domain.AccountID]map[domain.Asset]int64{}
	open := map[domain.OrderID]domain.AccountID{}
	ids := []domain.OrderID{}
	traded := 0

	for step := 1; step <= 1_500; step++ {
		var err error
		switch action := random.IntN(8); {
		case action == 0 && len(ids) > 0:
			id := ids[random.IntN(len(ids))]
			_, err = h.engine.Cancel(ctx, id, open[id])
		case action == 1 && len(ids) > 0:
			id := ids[random.IntN(len(ids))]
			reservation, held := h.engine.reserver.Reservation(id)
			if !held {
				continue
			}
			quantity, quantityErr := domain.NewQuantity(reservation.Symbol, 1+random.Int64N(30))
			if quantityErr != nil {
				t.Fatal(quantityErr)
			}
			var result matching.AmendResult
			result, err = h.engine.Amend(ctx, matching.Amendment{
				OrderID: id, AccountID: open[id],
				Price: h.price(reservation.Symbol, 90+random.Int64N(21)), Quantity: quantity,
			}, h.execution(random.Int64N(maxFeeBPS+1), random.Int64N(maxFeeBPS+1)))
			h.trades += int64(len(result.Trades))
			traded += len(result.Trades)
		default:
			account := domain.AccountID(1 + random.IntN(3))
			side := domain.OrderSide(1 + random.IntN(2))
			price := 90 + random.Int64N(21)
			market := random.IntN(8) == 0
			if market {
				price = 0
			}
			symbol := symbols[random.IntN(2)]
			order := h.order(symbol, domain.OrderID(step), account, side, price, 1+random.Int64N(30))
			if market && side == domain.OrderSideBuy {
				capped, capErr := order.WithMaxPrice(h.price(symbol, 100+random.Int64N(11)))
				if capErr != nil {
					t.Fatal(capErr)
				}
				order = &capped
			}
			var result matching.ProcessResult
			result, err = h.engine.SubmitDetailed(ctx, order, h.execution(random.Int64N(maxFeeBPS+1), random.Int64N(maxFeeBPS+1)))
			h.trades += int64(len(result.Trades))
			traded += len(result.Trades)
			open[order.ID()] = account
		}
		if err != nil && !errors.Is(err, domain.ErrInsufficientAvailable) && !errors.Is(err, matching.ErrSelfTrade) &&
			!errors.Is(err, matching.ErrOrderNotOpen) && !errors.Is(err, domain.ErrAmendQuantityNotAboveFilled) {
			t.Fatalf("step %d: %v", step, err)
		}

		for _, transaction := range h.engine.TakeTransactions() {
			apply(ledgerBalances, transaction)
		}
		held := map[domain.AccountID]map[domain.Asset]int64{}
		ids = ids[:0]
		for id := domain.OrderID(1); id <= domain.OrderID(step); id++ {
			reservation, exists := h.engine.reserver.Reservation(id)
			if !exists {
				continue
			}
			order, resting := h.engine.Order(reservation.Symbol.Code(), id)
			if !resting || order.RemainingQuantity != reservation.Remaining {
				t.Fatalf("step %d: order %d reservation %d, resting %v %d",
					step, id, reservation.Remaining, resting, order.RemainingQuantity)
			}
			ids = append(ids, id)
			if held[reservation.AccountID] == nil {
				held[reservation.AccountID] = map[domain.Asset]int64{}
			}
			held[reservation.AccountID][reservation.Amount.Asset()] += reservation.Amount.Units()
		}
		for _, symbol := range symbols {
			depth, err := h.engine.Depth(symbol.Code(), 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(depth.Bids) > 0 && len(depth.Asks) > 0 && depth.Bids[0].Price.Units() >= depth.Asks[0].Price.Units() {
				t.Fatalf("step %d: %s is crossed", step, symbol.Code())
			}
		}
		for _, asset := range assets {
			var total int64
			for id := domain.AccountID(1); id <= 3; id++ {
				balance, _ := h.engine.Balance(id, asset)
				total += balance.Available().Units() + balance.Held().Units()
				if balance.Held().Units() != held[id][asset] {
					t.Fatalf("step %d: account %d %s held %d, open orders %d",
						step, id, asset.Code(), balance.Held().Units(), held[id][asset])
				}
				if got := balance.Available().Units() + balance.Held().Units(); got != ledgerBalances[id][asset] {
					t.Fatalf("step %d: account %d %s = %d, ledger %d", step, id, asset.Code(), got, ledgerBalances[id][asset])
				}
			}
			fees := h.engine.CollectedFees(asset)
			if total+fees != -ledgerBalances[901][asset] || fees != ledgerBalances[900][asset] {
				t.Fatalf("step %d: %s not conserved: %d + %d", step, asset.Code(), total, fees)
			}
		}
	}
	if traded < 200 {
		t.Fatalf("only %d trades", traded)
	}
}

func apply(balances map[domain.AccountID]map[domain.Asset]int64, transaction ledger.Transaction) {
	for _, entry := range transaction.Entries() {
		if balances[entry.AccountID()] == nil {
			balances[entry.AccountID()] = map[domain.Asset]int64{}
		}
		balances[entry.AccountID()][entry.Asset()] += entry.Delta()
	}
}
