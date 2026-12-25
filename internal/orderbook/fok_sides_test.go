package orderbook

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestCanFullyFillSellStopsAtLimit(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	for _, price := range []int64{101_000, 99_000} {
		order := newOrderBookTestOrderForAccount(t, symbol, 2, price, domain.OrderSideBuy, 100)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		price int64
		want  bool
	}{{100_000, false}, {99_000, true}} {
		incoming := newOrderBookTestIncomingOrderWithQuantity(t, symbol, tc.price, domain.OrderSideSell, 200)
		got, err := book.CanFullyFill(incoming)
		if err != nil || got != tc.want {
			t.Fatalf("CanFullyFill() at %d = %v, %v; want %v", tc.price, got, err, tc.want)
		}
	}
}

func TestCanFullyFillMarketOrderTakesAnyPrice(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	maker := newOrderBookTestOrderForAccount(t, symbol, 2, 900_000, domain.OrderSideSell, 100)
	if err := book.AddOrder(maker); err != nil {
		t.Fatal(err)
	}
	got, err := book.CanFullyFill(newOrderBookTestMarketOrder(t, symbol, domain.OrderSideBuy))
	if err != nil || !got {
		t.Fatalf("CanFullyFill() = %v, %v; want true", got, err)
	}
}
