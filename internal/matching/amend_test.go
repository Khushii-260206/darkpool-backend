package matching

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func amendment(t *testing.T, symbol domain.Symbol, id domain.OrderID, account domain.AccountID, priceUnits, quantityUnits int64) Amendment {
	t.Helper()
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	return Amendment{OrderID: id, AccountID: account, Price: price, Quantity: quantity}
}

func bookState(t *testing.T, book *orderbook.OrderBook) [2][]orderbook.OrderSnapshot {
	t.Helper()
	var state [2][]orderbook.OrderSnapshot
	for i, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		snapshots, err := book.OpposingOrderSnapshots(side)
		if err != nil {
			t.Fatal(err)
		}
		state[i] = snapshots
	}
	return state
}

func queue(t *testing.T, book *orderbook.OrderBook) []domain.OrderID {
	t.Helper()
	ids := []domain.OrderID{}
	for _, snapshot := range bookState(t, book)[0] {
		ids = append(ids, snapshot.ID)
	}
	return ids
}

func twoAsks(t *testing.T, options ...EngineOption) (domain.Symbol, *orderbook.OrderBook, *Engine, *domain.Order, *domain.Order, domain.AccountID) {
	t.Helper()
	symbol, book, owner, other := newMatchingTestSetup(t)
	engine, err := NewEngine(book, options...)
	if err != nil {
		t.Fatal(err)
	}
	first := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	second := newMatchingTestOrder(t, symbol, other, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	processMatchingOrder(t, engine, first)
	processMatchingOrder(t, engine, second)
	return symbol, book, engine, first, second, other
}

func TestAmendPriority(t *testing.T) {
	cases := []struct {
		name      string
		price     int64
		quantity  int64
		kept      bool
		firstLast bool
	}{
		{"quantity down", 100_000, 300, true, false},
		{"unchanged", 100_000, 500, true, false},
		{"quantity up", 100_000, 700, false, true},
		{"price up", 101_000, 500, false, true},
		{"price up and quantity down", 101_000, 200, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, engine, first, second, _ := twoAsks(t)
			result, err := engine.Amend(amendment(t, symbol, first.ID(), first.AccountID(), tc.price, tc.quantity), newMatchingTestExecution())
			if err != nil {
				t.Fatal(err)
			}
			if result.PriorityKept != tc.kept || len(result.Trades) != 0 {
				t.Fatalf("result = %+v", result)
			}
			if result.Order.Price.Units() != tc.price || result.Order.Quantity.Units() != tc.quantity || result.Order.Status != domain.OrderStatusOpen {
				t.Fatalf("order = %+v", result.Order)
			}
			want := []domain.OrderID{first.ID(), second.ID()}
			if tc.firstLast {
				want = []domain.OrderID{second.ID(), first.ID()}
			}
			if got := queue(t, book); !reflect.DeepEqual(got, want) {
				t.Fatalf("queue = %v, want %v", got, want)
			}
			if err := book.CheckInvariants(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAmendKeepsFilledQuantity(t *testing.T) {
	symbol, book, engine, first, _, other := twoAsks(t)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, other+1, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 200))

	for _, quantity := range []int64{100, 200} {
		_, err := engine.Amend(amendment(t, symbol, first.ID(), first.AccountID(), 100_000, quantity), newMatchingTestExecution())
		if !errors.Is(err, domain.ErrAmendQuantityNotAboveFilled) {
			t.Fatalf("quantity %d error = %v", quantity, err)
		}
	}
	for _, step := range []struct{ price, quantity, remaining int64 }{
		{100_000, 300, 100},
		{100_000, 900, 700},
		{102_000, 900, 700},
	} {
		result, err := engine.Amend(amendment(t, symbol, first.ID(), first.AccountID(), step.price, step.quantity), newMatchingTestExecution())
		if err != nil {
			t.Fatal(err)
		}
		if result.Order.FilledUnits != 200 || result.Order.RemainingQuantity != step.remaining || result.Order.Status != domain.OrderStatusPartiallyFilled {
			t.Fatalf("order = %+v", result.Order)
		}
		if err := book.CheckInvariants(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAmendIntoCrossingPriceTrades(t *testing.T) {
	cases := []struct {
		name     string
		quantity int64
		trades   int
		status   domain.OrderStatus
		resting  bool
	}{
		{"fully filled", 300, 1, domain.OrderStatusFilled, false},
		{"remainder rests", 900, 1, domain.OrderStatusPartiallyFilled, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, owner, other := newMatchingTestSetup(t)
			engine := newMatchingTestEngine(t, book)
			bid := newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 400)
			ask := newMatchingTestOrder(t, symbol, other, domain.OrderSideSell, domain.OrderTypeLimit, 105_000, 500)
			processMatchingOrder(t, engine, bid)
			processMatchingOrder(t, engine, ask)
			execution := newMatchingTestExecution()
			result, err := engine.Amend(amendment(t, symbol, ask.ID(), other, 100_000, tc.quantity), execution)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Trades) != tc.trades || result.Order.Status != tc.status {
				t.Fatalf("result = %+v", result)
			}
			trade := result.Trades[0]
			if trade.Price().Units() != 100_000 || trade.MakerOrderID() != bid.ID() || trade.TakerOrderID() != ask.ID() || trade.ID() != execution.FirstTradeID {
				t.Fatalf("trade = %+v", trade)
			}
			if _, resting := book.GetOrderSnapshot(ask.ID()); resting != tc.resting {
				t.Fatalf("resting = %v, want %v", resting, tc.resting)
			}
			if err := book.CheckInvariants(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRejectedAmendLeavesBookUnchanged(t *testing.T) {
	symbol, book, engine, first, second, other := twoAsks(t)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, other+1, domain.OrderSideBuy, domain.OrderTypeLimit, 99_000, 500))
	before := bookState(t, book)
	valid := amendment(t, symbol, first.ID(), first.AccountID(), 101_000, 500)

	wrongAccount := valid
	wrongAccount.AccountID = second.AccountID()
	unknown := valid
	unknown.OrderID = 1 << 40
	noPrice := valid
	noPrice.Price = domain.Price{}
	noQuantity := valid
	noQuantity.Quantity = domain.Quantity{}

	for name, tc := range map[string]struct {
		amendment Amendment
		want      error
	}{
		"wrong account": {wrongAccount, ErrOrderNotOpen},
		"unknown order": {unknown, ErrOrderNotOpen},
		"no price":      {noPrice, domain.ErrInvalidPriceSymbol},
		"no quantity":   {noQuantity, domain.ErrOrderQuantitySymbolMismatch},
	} {
		if _, err := engine.Amend(tc.amendment, newMatchingTestExecution()); !errors.Is(err, tc.want) {
			t.Errorf("%s error = %v, want %v", name, err, tc.want)
		}
	}
	if _, err := engine.Amend(valid, ExecutionMetadata{}); !errors.Is(err, ErrInvalidExecution) {
		t.Errorf("empty execution error = %v", err)
	}
	var missing *Engine
	if _, err := missing.Amend(valid, newMatchingTestExecution()); !errors.Is(err, ErrNilOrderBook) {
		t.Errorf("nil engine error = %v", err)
	}
	if after := bookState(t, book); !reflect.DeepEqual(before, after) {
		t.Fatalf("book changed: %+v -> %+v", before, after)
	}
}

func TestAmendWhileHalted(t *testing.T) {
	symbol, book, engine, first, _, _ := twoAsks(t)
	if err := engine.SetStatus(domain.SymbolStatusHalted); err != nil {
		t.Fatal(err)
	}
	before := bookState(t, book)
	for _, change := range []struct{ price, quantity int64 }{{101_000, 500}, {100_000, 600}} {
		_, err := engine.Amend(amendment(t, symbol, first.ID(), first.AccountID(), change.price, change.quantity), newMatchingTestExecution())
		if !errors.Is(err, domain.ErrSymbolNotTrading) {
			t.Fatalf("error = %v, want %v", err, domain.ErrSymbolNotTrading)
		}
	}
	if !reflect.DeepEqual(before, bookState(t, book)) {
		t.Fatal("book changed")
	}
	if _, err := engine.Amend(amendment(t, symbol, first.ID(), first.AccountID(), 100_000, 300), newMatchingTestExecution()); err != nil {
		t.Fatalf("reduce while halted error = %v", err)
	}
}

func TestAmendPostOnlyWouldTrade(t *testing.T) {
	symbol, book, owner, other := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 500))
	price, err := domain.NewPrice(symbol, 105_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 500)
	if err != nil {
		t.Fatal(err)
	}
	postOnly, err := domain.NewOrder(999_999, "post-only", other, symbol, domain.OrderSideSell, domain.OrderTypeLimit, domain.TimeInForceGTC, &price, quantity, true, 1, matchingTestTime)
	if err != nil {
		t.Fatal(err)
	}
	processMatchingOrder(t, engine, &postOnly)
	before := bookState(t, book)
	_, err = engine.Amend(amendment(t, symbol, postOnly.ID(), other, 100_000, 500), newMatchingTestExecution())
	if !errors.Is(err, ErrPostOnlyWouldTrade) {
		t.Fatalf("error = %v, want %v", err, ErrPostOnlyWouldTrade)
	}
	if !reflect.DeepEqual(before, bookState(t, book)) {
		t.Fatal("book changed")
	}
}

func TestAmendPriceBand(t *testing.T) {
	symbol := newRejectSymbol(t, "SOL", 500, domain.SymbolStatusTrading)
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	maker, err := buildOrder(defaultOrderSpec(symbol))
	if err != nil {
		t.Fatal(err)
	}
	addRestingOrder(t, book, &maker)
	engine := newMatchingTestEngine(t, book)
	execution := newMatchingTestExecution()

	move := amendment(t, symbol, maker.ID(), maker.AccountID(), 104_000, 1000)
	if _, err := engine.Amend(move, execution); !errors.Is(err, ErrInvalidPriceBandReference) {
		t.Fatalf("missing reference error = %v", err)
	}
	reference, err := domain.NewPrice(symbol, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	execution.ReferencePrice = &reference
	outside := amendment(t, symbol, maker.ID(), maker.AccountID(), 106_000, 1000)
	if _, err := engine.Amend(outside, execution); !errors.Is(err, ErrPriceOutsideBand) {
		t.Fatalf("outside band error = %v", err)
	}
	if _, err := engine.Amend(move, execution); err != nil {
		t.Fatal(err)
	}
}

func TestAmendSelfTrade(t *testing.T) {
	cases := []struct {
		mode    SelfTradePrevention
		want    error
		status  domain.OrderStatus
		resting int
	}{
		{SelfTradeCancelNewest, ErrSelfTrade, domain.OrderStatusCancelled, 1},
		{SelfTradeCancelOldest, nil, domain.OrderStatusOpen, 1},
		{SelfTradeDecrementBoth, nil, domain.OrderStatusCancelled, 0},
	}
	for _, tc := range cases {
		symbol, book, owner, _ := newMatchingTestSetup(t)
		engine, err := NewEngine(book, WithSelfTradePrevention(tc.mode))
		if err != nil {
			t.Fatal(err)
		}
		bid := newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 500)
		ask := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 105_000, 500)
		processMatchingOrder(t, engine, bid)
		processMatchingOrder(t, engine, ask)
		result, err := engine.Amend(amendment(t, symbol, ask.ID(), owner, 100_000, 500), newMatchingTestExecution())
		if !errors.Is(err, tc.want) || len(result.Trades) != 0 || result.Order.Status != tc.status {
			t.Fatalf("mode %d: result = %+v, err = %v", tc.mode, result, err)
		}
		state := bookState(t, book)
		if got := len(state[0]) + len(state[1]); got != tc.resting {
			t.Fatalf("mode %d: resting = %d, want %d", tc.mode, got, tc.resting)
		}
		if err := book.CheckInvariants(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRandomAmendsKeepInvariants(t *testing.T) {
	for _, mode := range []SelfTradePrevention{SelfTradeCancelNewest, SelfTradeCancelOldest, SelfTradeDecrementBoth} {
		for seed := range uint64(200) {
			random := rand.New(rand.NewPCG(seed, uint64(mode)))
			symbol, book, account, _ := newMatchingTestSetup(t)
			engine, err := NewEngine(book, WithSelfTradePrevention(mode))
			if err != nil {
				t.Fatal(err)
			}
			placed := []*domain.Order{}
			for step := range 200 {
				price := int64(98+random.IntN(5)) * 1000
				quantity := int64(1+random.IntN(8)) * 100
				owner := account + domain.AccountID(random.IntN(3))
				if len(placed) == 0 || random.IntN(2) == 0 {
					side := domain.OrderSide(1 + random.IntN(2))
					order := newMatchingTestOrder(t, symbol, owner, side, domain.OrderTypeLimit, price, quantity)
					if _, err := engine.Process(order, newMatchingTestExecution()); err != nil && !errors.Is(err, ErrSelfTrade) {
						t.Fatal(err)
					}
					placed = append(placed, order)
				} else {
					target := placed[random.IntN(len(placed))]
					before, resting := book.GetOrderSnapshot(target.ID())
					state := bookState(t, book)
					result, err := engine.Amend(amendment(t, symbol, target.ID(), target.AccountID(), price, quantity), newMatchingTestExecution())
					switch {
					case !resting:
						if !errors.Is(err, ErrOrderNotOpen) {
							t.Fatalf("seed %d step %d: error = %v", seed, step, err)
						}
					case quantity <= before.FilledUnits:
						if !errors.Is(err, domain.ErrAmendQuantityNotAboveFilled) || !reflect.DeepEqual(state, bookState(t, book)) {
							t.Fatalf("seed %d step %d: error = %v", seed, step, err)
						}
					default:
						if err != nil && !errors.Is(err, ErrSelfTrade) {
							t.Fatalf("seed %d step %d: %v", seed, step, err)
						}
						filled := before.FilledUnits
						for _, trade := range result.Trades {
							filled += trade.Quantity().Units()
						}
						if result.Order.FilledUnits != filled {
							t.Fatalf("seed %d step %d: filled = %d, want %d", seed, step, result.Order.FilledUnits, filled)
						}
					}
				}
				if err := book.CheckInvariants(); err != nil {
					t.Fatalf("mode %d seed %d step %d: %v", mode, seed, step, err)
				}
			}
		}
	}
}

func TestAmendOrderReducedBelowMinimum(t *testing.T) {
	base, _, owner, _ := newMatchingTestSetup(t)
	lot := int64(base.LotSize())
	symbol, err := domain.NewSymbolWithConfig(base.Code(), base.BaseAsset(), base.QuoteAsset(), base.TickSize(), base.LotSize(), domain.SymbolConfig{
		MinQuantity: uint64(10 * lot),
		MaxQuantity: uint64(100 * lot),
		Status:      domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeDecrementBoth))
	if err != nil {
		t.Fatal(err)
	}
	maker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 20*lot)
	processMatchingOrder(t, engine, maker)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 15*lot))

	rejected := []struct {
		name     string
		price    int64
		quantity int64
	}{
		{"quantity up below minimum", 100_000, 6 * lot},
		{"price change below minimum", 101_000, 5 * lot},
	}
	for _, tc := range rejected {
		before := bookState(t, book)
		_, err := engine.Amend(amendment(t, symbol, maker.ID(), owner, tc.price, tc.quantity), newMatchingTestExecution())
		if !errors.Is(err, domain.ErrQuantityBelowMinimum) || !reflect.DeepEqual(before, bookState(t, book)) {
			t.Fatalf("%s: error = %v", tc.name, err)
		}
	}

	for _, quantity := range []int64{5 * lot, 4 * lot} {
		result, err := engine.Amend(amendment(t, symbol, maker.ID(), owner, 100_000, quantity), newMatchingTestExecution())
		if err != nil || !result.PriorityKept || result.Order.RemainingQuantity != quantity {
			t.Fatalf("Amend(%d) = %+v, %v", quantity, result, err)
		}
	}
	if err := book.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func TestAmendCannotReduceBelowMinimum(t *testing.T) {
	order := newMinimumTestOrder(t)
	price, _ := order.Price()
	quantity, err := domain.NewQuantity(order.Symbol(), int64(order.Symbol().LotSize()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := order.Replaced(price, quantity); !errors.Is(err, domain.ErrQuantityBelowMinimum) {
		t.Fatalf("Replaced() error = %v", err)
	}
}

func newMinimumTestOrder(t *testing.T) domain.Order {
	t.Helper()
	base, _, owner, _ := newMatchingTestSetup(t)
	lot := int64(base.LotSize())
	symbol, err := domain.NewSymbolWithConfig(base.Code(), base.BaseAsset(), base.QuoteAsset(), base.TickSize(), base.LotSize(), domain.SymbolConfig{
		MinQuantity: uint64(10 * lot),
		MaxQuantity: uint64(100 * lot),
		Status:      domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	order := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 20*lot)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	return *order
}

func TestWorkerAmend(t *testing.T) {
	symbol, book, owner, _ := newMatchingTestSetup(t)
	worker, err := NewWorker(newMatchingTestEngine(t, book), 4)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	maker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	if _, err := worker.Submit(ctx, maker, newMatchingTestExecution()); err != nil {
		t.Fatal(err)
	}
	change := amendment(t, symbol, maker.ID(), owner, 100_000, 300)
	result, err := worker.Amend(ctx, change, newMatchingTestExecution())
	if err != nil || !result.PriorityKept || result.Order.RemainingQuantity != 300 {
		t.Fatalf("Amend() = %+v, %v", result, err)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Amend(ctx, change, newMatchingTestExecution()); !errors.Is(err, ErrWorkerClosed) {
		t.Fatalf("Amend() after close error = %v", err)
	}
}
