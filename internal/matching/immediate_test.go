package matching

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type level struct{ price, quantity int64 }

func sweepBook(t *testing.T, side domain.OrderSide, levels []level) (domain.Symbol, *orderbook.OrderBook, *Engine, domain.AccountID) {
	t.Helper()
	symbol, book, maker, taker := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	makerSide := domain.OrderSideSell
	if side == domain.OrderSideSell {
		makerSide = domain.OrderSideBuy
	}
	for _, l := range levels {
		processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, maker, makerSide, domain.OrderTypeLimit, l.price, l.quantity))
	}
	return symbol, book, engine, taker
}

func TestImmediateOrdersSweepLevels(t *testing.T) {
	asks := []level{{100_000, 200}, {101_000, 300}, {103_000, 400}}
	bids := []level{{100_000, 200}, {99_000, 300}, {97_000, 400}}
	cases := []struct {
		name      string
		orderType domain.OrderType
		tif       domain.TimeInForce
		steps     int64
		quantity  int64
		want      []level
		err       error
	}{
		{"market IOC takes every level", domain.OrderTypeMarket, domain.TimeInForceIOC, 0, 900, []level{{0, 200}, {1, 300}, {3, 400}}, nil},
		{"market IOC larger than the book", domain.OrderTypeMarket, domain.TimeInForceIOC, 0, 2000, []level{{0, 200}, {1, 300}, {3, 400}}, nil},
		{"market IOC stops when filled", domain.OrderTypeMarket, domain.TimeInForceIOC, 0, 300, []level{{0, 200}, {1, 100}}, nil},
		{"market FOK equal to the book", domain.OrderTypeMarket, domain.TimeInForceFOK, 0, 900, []level{{0, 200}, {1, 300}, {3, 400}}, nil},
		{"market FOK one lot over", domain.OrderTypeMarket, domain.TimeInForceFOK, 0, 1000, nil, ErrInsufficientLiquidity},
		{"limit IOC stops at its price", domain.OrderTypeLimit, domain.TimeInForceIOC, 1, 900, []level{{0, 200}, {1, 300}}, nil},
		{"limit IOC between levels", domain.OrderTypeLimit, domain.TimeInForceIOC, 2, 900, []level{{0, 200}, {1, 300}}, nil},
		{"limit FOK fills within its price", domain.OrderTypeLimit, domain.TimeInForceFOK, 1, 500, []level{{0, 200}, {1, 300}}, nil},
		{"limit FOK needs a worse price", domain.OrderTypeLimit, domain.TimeInForceFOK, 1, 600, nil, ErrInsufficientLiquidity},
	}
	for _, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		levels, step, sideName := asks, int64(1000), "buy/"
		if side == domain.OrderSideSell {
			levels, step, sideName = bids, -1000, "sell/"
		}
		for _, tc := range cases {
			t.Run(sideName+tc.name, func(t *testing.T) {
				symbol, book, engine, account := sweepBook(t, side, levels)
				price := int64(0)
				if tc.orderType == domain.OrderTypeLimit {
					price = 100_000 + tc.steps*step
				}
				taker := newMatchingTestOrderWithTIF(t, symbol, account, side, tc.orderType, tc.tif, price, tc.quantity)
				before := bookState(t, book)
				trades, err := engine.Process(taker, newMatchingTestExecution())
				if !errors.Is(err, tc.err) {
					t.Fatalf("error = %v, want %v", err, tc.err)
				}
				got := []level{}
				for _, trade := range trades {
					got = append(got, level{(trade.Price().Units() - 100_000) / step, trade.Quantity().Units()})
				}
				if len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
					t.Fatalf("trades = %v, want %v", got, tc.want)
				}
				if tc.err != nil && (!reflect.DeepEqual(before, bookState(t, book)) || taker.Status() != domain.OrderStatusNew) {
					t.Fatal("rejected order changed state")
				}
				if _, rests := book.GetOrderSnapshot(taker.ID()); rests {
					t.Fatal("immediate order rests on the book")
				}
				if err := book.CheckInvariants(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestImmediateOrdersAgainstOwnLiquidity(t *testing.T) {
	cases := []struct {
		mode    SelfTradePrevention
		tif     domain.TimeInForce
		err     error
		filled  int64
		ownLeft int64
	}{
		{SelfTradeCancelNewest, domain.TimeInForceIOC, ErrSelfTrade, 200, 300},
		{SelfTradeCancelOldest, domain.TimeInForceIOC, nil, 400, 0},
		{SelfTradeDecrementBoth, domain.TimeInForceIOC, nil, 300, 0},
		{SelfTradeCancelNewest, domain.TimeInForceFOK, ErrInsufficientLiquidity, 0, 300},
		{SelfTradeCancelOldest, domain.TimeInForceFOK, ErrInsufficientLiquidity, 0, 300},
		{SelfTradeDecrementBoth, domain.TimeInForceFOK, ErrInsufficientLiquidity, 0, 300},
	}
	for _, tc := range cases {
		symbol, book, other, account := newMatchingTestSetup(t)
		engine, err := NewEngine(book, WithSelfTradePrevention(tc.mode))
		if err != nil {
			t.Fatal(err)
		}
		first := newMatchingTestOrder(t, symbol, other, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 200)
		own := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 101_000, 300)
		last := newMatchingTestOrder(t, symbol, other, domain.OrderSideSell, domain.OrderTypeLimit, 102_000, 200)
		for _, order := range []*domain.Order{first, own, last} {
			processMatchingOrder(t, engine, order)
		}
		taker := newMatchingTestOrderWithTIF(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeMarket, tc.tif, 0, 600)
		_, err = engine.Process(taker, newMatchingTestExecution())
		snapshot, _ := book.GetOrderSnapshot(own.ID())
		if !errors.Is(err, tc.err) || taker.FilledUnits() != tc.filled || snapshot.RemainingQuantity != tc.ownLeft {
			t.Errorf("mode %d tif %d: filled = %d, own left = %d, error = %v", tc.mode, tc.tif, taker.FilledUnits(), snapshot.RemainingQuantity, err)
		}
		if err := book.CheckInvariants(); err != nil {
			t.Fatal(err)
		}
	}
}

func expectedFill(
	makers []orderbook.OrderSnapshot,
	mode SelfTradePrevention,
	account domain.AccountID,
	side domain.OrderSide,
	orderType domain.OrderType,
	limit int64,
	quantity int64,
) (filled int64, complete bool) {
	remaining := quantity
	for _, maker := range makers {
		price := maker.Price.Units()
		if orderType == domain.OrderTypeLimit &&
			(side == domain.OrderSideBuy && price > limit || side == domain.OrderSideSell && price < limit) {
			break
		}
		take := min(remaining, maker.RemainingQuantity)
		if maker.AccountID == account {
			if mode == SelfTradeCancelNewest {
				break
			}
			if mode == SelfTradeDecrementBoth {
				remaining -= take
			}
		} else {
			remaining -= take
			filled += take
		}
		if remaining == 0 {
			break
		}
	}
	return filled, filled == quantity
}

func TestRandomImmediateOrdersMatchModel(t *testing.T) {
	for _, mode := range []SelfTradePrevention{SelfTradeCancelNewest, SelfTradeCancelOldest, SelfTradeDecrementBoth} {
		for seed := range uint64(2000) {
			random := rand.New(rand.NewPCG(seed, uint64(mode)))
			symbol, book, account, _ := newMatchingTestSetup(t)
			engine, err := NewEngine(book, WithSelfTradePrevention(mode))
			if err != nil {
				t.Fatal(err)
			}
			side := domain.OrderSide(1 + random.IntN(2))
			makerSide, base, step := domain.OrderSideSell, int64(100_000), int64(1000)
			if side == domain.OrderSideSell {
				makerSide, base, step = domain.OrderSideBuy, 100_000, -1000
			}
			for range random.IntN(8) {
				owner := account + domain.AccountID(random.IntN(4))
				price := base + step*int64(random.IntN(4))
				processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, owner, makerSide, domain.OrderTypeLimit, price, int64(1+random.IntN(5))*100))
			}
			orderType := domain.OrderType(1 + random.IntN(2))
			tif := domain.TimeInForce(2 + random.IntN(2))
			limit, quantity := int64(0), int64(1+random.IntN(12))*100
			if orderType == domain.OrderTypeLimit {
				limit = base + step*int64(random.IntN(5)-1)
			}
			makers, err := book.OpposingOrderSnapshots(side)
			if err != nil {
				t.Fatal(err)
			}
			want, complete := expectedFill(makers, mode, account, side, orderType, limit, quantity)
			before := bookState(t, book)
			taker := newMatchingTestOrderWithTIF(t, symbol, account, side, orderType, tif, limit, quantity)
			trades, err := engine.Process(taker, newMatchingTestExecution())

			var traded int64
			for _, trade := range trades {
				traded += trade.Quantity().Units()
			}
			if tif == domain.TimeInForceFOK && !complete {
				if !errors.Is(err, ErrInsufficientLiquidity) || traded != 0 || !reflect.DeepEqual(before, bookState(t, book)) {
					t.Fatalf("mode %d seed %d: FOK traded %d, error = %v", mode, seed, traded, err)
				}
				continue
			}
			if err != nil && !errors.Is(err, ErrSelfTrade) {
				t.Fatalf("mode %d seed %d: %v", mode, seed, err)
			}
			if traded != want || taker.FilledUnits() != want || !taker.Status().IsTerminal() {
				t.Fatalf("mode %d seed %d: traded %d, want %d, status = %d", mode, seed, traded, want, taker.Status())
			}
			if _, rests := book.GetOrderSnapshot(taker.ID()); rests {
				t.Fatalf("mode %d seed %d: immediate order rests", mode, seed)
			}
			if err := book.CheckInvariants(); err != nil {
				t.Fatalf("mode %d seed %d: %v", mode, seed, err)
			}
		}
	}
}
