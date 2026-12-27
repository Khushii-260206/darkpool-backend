package matching

import (
	"errors"
	"math"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func extremeSetup(t *testing.T, bandBPS uint32) (domain.Symbol, *orderbook.OrderBook, *Engine) {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbolWithConfig("BTC-USD", base, quote, 1, 1, domain.SymbolConfig{
		MinQuantity:  1,
		MaxQuantity:  math.MaxInt64,
		PriceBandBPS: bandBPS,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	return symbol, book, newMatchingTestEngine(t, book)
}

func TestScenarioExtremePriceAndQuantity(t *testing.T) {
	cases := []struct {
		name     string
		price    int64
		quantity int64
	}{
		{"smallest", 1, 1},
		{"largest price", math.MaxInt64, 1},
		{"largest quantity", 1, math.MaxInt64},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, engine := extremeSetup(t, 0)
			maker := newMatchingTestOrder(t, symbol, 1, domain.OrderSideSell, domain.OrderTypeLimit, tc.price, tc.quantity)
			processMatchingOrder(t, engine, maker)
			taker := newMatchingTestOrder(t, symbol, 2, domain.OrderSideBuy, domain.OrderTypeLimit, tc.price, tc.quantity)
			trades := processMatchingOrder(t, engine, taker)
			if len(trades) != 1 || trades[0].Price().Units() != tc.price || trades[0].Quantity().Units() != tc.quantity {
				t.Fatalf("trades = %+v", trades)
			}
			if _, resting := book.GetOrderSnapshot(maker.ID()); resting || taker.Status() != domain.OrderStatusFilled {
				t.Fatalf("maker resting = %v, taker status = %d", resting, taker.Status())
			}
		})
	}
}

func TestScenarioNotionalOverflowIsRejected(t *testing.T) {
	symbol, _, _ := extremeSetup(t, 0)
	spec := defaultOrderSpec(symbol)
	spec.price, spec.quantity = math.MaxInt64, 2
	_, err := buildOrder(spec)
	if !errors.Is(err, domain.ErrNotionalOverflow) || RejectCodeFor(err) != RejectNotionalTooLarge {
		t.Fatalf("error = %v", err)
	}
}

func TestScenarioLevelTotalBeyondInt64(t *testing.T) {
	symbol, book, engine := extremeSetup(t, 0)
	for account := range domain.AccountID(2) {
		processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, account+1, domain.OrderSideSell, domain.OrderTypeLimit, 1, math.MaxInt64))
	}
	if _, err := book.Depth(1); !errors.Is(err, orderbook.ErrDepthOverflow) {
		t.Fatalf("Depth() error = %v, want %v", err, orderbook.ErrDepthOverflow)
	}
	taker := newMatchingTestOrderWithTIF(t, symbol, 3, domain.OrderSideBuy, domain.OrderTypeMarket, domain.TimeInForceFOK, 0, math.MaxInt64)
	if trades := processMatchingOrder(t, engine, taker); len(trades) != 1 || taker.Status() != domain.OrderStatusFilled {
		t.Fatalf("trades = %d, status = %d", len(trades), taker.Status())
	}
}

func TestScenarioPriceBandAtExtremePrice(t *testing.T) {
	symbol, _, engine := extremeSetup(t, 10_000)
	reference, err := domain.NewPrice(symbol, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	execution := newMatchingTestExecution()
	execution.ReferencePrice = &reference
	order := newMatchingTestOrder(t, symbol, 1, domain.OrderSideBuy, domain.OrderTypeLimit, math.MaxInt64, 1)
	if _, err := engine.Process(order, execution); err != nil {
		t.Fatalf("Process() error = %v", err)
	}
}

func TestScenarioLargestTradeIDAndSequence(t *testing.T) {
	symbol, _, engine := extremeSetup(t, 0)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, 1, domain.OrderSideSell, domain.OrderTypeLimit, 100, 1))
	execution := newMatchingTestExecution()
	execution.FirstTradeID, execution.Sequence = math.MaxInt64, math.MaxInt64
	execution.TakerFeeBPS, execution.MakerFeeBPS = domain.MaxFeeBPS, domain.MaxFeeBPS
	trades, err := engine.Process(newMatchingTestOrder(t, symbol, 2, domain.OrderSideBuy, domain.OrderTypeLimit, 100, 1), execution)
	if err != nil || len(trades) != 1 || trades[0].ID() != math.MaxInt64 || trades[0].Sequence() != math.MaxInt64 {
		t.Fatalf("trades = %+v, error = %v", trades, err)
	}
}
