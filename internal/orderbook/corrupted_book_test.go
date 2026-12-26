package orderbook_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func corruptOrder(t *testing.T, symbol domain.Symbol, id int64, side domain.OrderSide, quantityUnits int64) *domain.Order {
	t.Helper()
	price, err := domain.NewPrice(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(domain.OrderID(id), "client-"+domain.OrderID(id).String(), domain.AccountID(id), symbol, side,
		domain.OrderTypeLimit, domain.TimeInForceGTC, &price, quantity, false, id, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestEngineOnCorruptedBook(t *testing.T) {
	cases := []struct {
		name    string
		corrupt func(*orderbook.OrderBook)
		side    domain.OrderSide
		want    error
	}{
		{"cancelled order left resting", func(b *orderbook.OrderBook) { b.CorruptStatus(2) }, domain.OrderSideBuy, matching.ErrInvalidMakerOrder},
		{"order missing from index", func(b *orderbook.OrderBook) { b.CorruptIndex(2) }, domain.OrderSideBuy, orderbook.ErrOrderNotFound},
		{"order queued twice", func(b *orderbook.OrderBook) { b.CorruptDuplicate(2) }, domain.OrderSideBuy, orderbook.ErrDuplicateFill},
		{"element that is not an order", func(b *orderbook.OrderBook) { b.CorruptElement(2) }, domain.OrderSideBuy, orderbook.ErrCorruptPriceLevelOrder},
		{"missing price level", func(b *orderbook.OrderBook) { b.CorruptNilLevel() }, domain.OrderSideBuy, nil},
		{"order on the wrong side", func(b *orderbook.OrderBook) { b.CorruptSide() }, domain.OrderSideSell, matching.ErrInvalidMakerOrder},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, err := domain.NewAsset("BTC", "Bitcoin", 0)
			if err != nil {
				t.Fatal(err)
			}
			quote, err := domain.NewAsset("USD", "US Dollar", 2)
			if err != nil {
				t.Fatal(err)
			}
			symbol, err := domain.NewSymbol("BTC-USD", base, quote, 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			book, err := orderbook.NewOrderBook(symbol)
			if err != nil {
				t.Fatal(err)
			}
			engine, err := matching.NewEngine(book)
			if err != nil {
				t.Fatal(err)
			}
			execution := matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: time.Unix(1, 0)}
			for id := range int64(2) {
				if _, err := engine.Process(corruptOrder(t, symbol, id+1, domain.OrderSideSell, 5), execution); err != nil {
					t.Fatal(err)
				}
			}
			tc.corrupt(book)
			before := []orderbook.OrderSnapshot{}
			for _, id := range []domain.OrderID{1, 2} {
				snapshot, _ := book.GetOrderSnapshot(id)
				before = append(before, snapshot)
			}

			taker := corruptOrder(t, symbol, 3, tc.side, 20)
			trades, err := engine.Process(taker, execution)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if code := matching.RejectCodeFor(err); code == matching.RejectNone {
				t.Fatalf("reject code for %v is empty", err)
			}
			if len(trades) != 0 || taker.Status() != domain.OrderStatusNew || taker.FilledUnits() != 0 {
				t.Fatalf("trades = %d, taker = %+v", len(trades), taker)
			}
			for i, id := range []domain.OrderID{1, 2} {
				snapshot, _ := book.GetOrderSnapshot(id)
				if !reflect.DeepEqual(snapshot, before[i]) {
					t.Fatalf("order %d changed: %+v", id, snapshot)
				}
			}
			if err := book.CheckInvariants(); !errors.Is(err, orderbook.ErrBookInvariant) {
				t.Fatalf("CheckInvariants() = %v, want %v", err, orderbook.ErrBookInvariant)
			}
		})
	}
}

func TestCrossedBookIsOnlyCaughtByTheInvariantCheck(t *testing.T) {
	base, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbol("BTC-USD", base, quote, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	for id, side := range []domain.OrderSide{domain.OrderSideSell, domain.OrderSideBuy} {
		order := corruptOrder(t, symbol, int64(id+1), side, 5)
		if err := order.Open(); err != nil {
			t.Fatal(err)
		}
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.CheckInvariants(); !errors.Is(err, orderbook.ErrBookInvariant) {
		t.Fatalf("CheckInvariants() = %v, want %v", err, orderbook.ErrBookInvariant)
	}
}
