package orderbook

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestCanFullyFillVariants(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	for _, maker := range []struct {
		account domain.AccountID
		price   int64
	}{{2, 100_000}, {1, 100_000}, {3, 101_000}} {
		order := newOrderBookTestOrderForAccount(t, symbol, maker.account, maker.price, domain.OrderSideSell, 100)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name     string
		price    int64
		quantity int64
		strict   bool
		skipping bool
	}{
		{"satisfied before own order", 101_000, 100, true, true},
		{"needs liquidity behind own order", 101_000, 200, false, true},
		{"own quantity never counts", 101_000, 300, false, false},
		{"limit excludes worse level", 100_000, 200, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			incoming := newOrderBookTestIncomingOrderWithQuantity(t, symbol, tc.price, domain.OrderSideBuy, tc.quantity)
			strict, err := book.CanFullyFill(incoming)
			if err != nil || strict != tc.strict {
				t.Fatalf("CanFullyFill() = %v, %v; want %v", strict, err, tc.strict)
			}
			skipping, err := book.CanFullyFillSkippingOwnOrders(incoming)
			if err != nil || skipping != tc.skipping {
				t.Fatalf("CanFullyFillSkippingOwnOrders() = %v, %v; want %v", skipping, err, tc.skipping)
			}
		})
	}
}

func TestCanFullyFillRejectsBadInput(t *testing.T) {
	var missing *OrderBook
	if _, err := missing.CanFullyFill(nil); err == nil {
		t.Fatal("expected error for nil order book")
	}
	if _, err := newTestOrderBook(t).CanFullyFill(nil); !errors.Is(err, ErrNilOrder) {
		t.Fatalf("error = %v, want %v", err, ErrNilOrder)
	}
}
