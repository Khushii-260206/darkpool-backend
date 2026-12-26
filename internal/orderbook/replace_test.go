package orderbook

import (
	"errors"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestFailedReplaceRestoresQueuePosition(t *testing.T) {
	for position := range 3 {
		symbol := newOrderBookTestSymbol(t)
		book, err := NewOrderBook(symbol)
		if err != nil {
			t.Fatal(err)
		}
		orders := []*domain.Order{}
		for range 3 {
			order := newOrderBookTestOrder(t, symbol, 100_000, domain.OrderSideSell)
			if err := book.AddOrder(order); err != nil {
				t.Fatal(err)
			}
			orders = append(orders, order)
		}
		before, err := book.OpposingOrderSnapshots(domain.OrderSideBuy)
		if err != nil {
			t.Fatal(err)
		}
		duplicate := orders[(position+1)%3]
		if err := book.ApplyChanges(MatchChanges{Replaces: orders[position].ID(), Resting: duplicate}); !errors.Is(err, ErrDuplicateOrder) {
			t.Fatal("expected duplicate order error")
		}
		after, err := book.OpposingOrderSnapshots(domain.OrderSideBuy)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("position %d: book changed: %+v", position, after)
		}
		if err := book.CheckInvariants(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReplaceRemovesEmptyLevelAndRejectsBadTargets(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		price := int64(90_000)
		if side == domain.OrderSideSell {
			price = 110_000
		}
		order := newOrderBookTestOrder(t, symbol, price, side)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
		if err := book.ApplyChanges(MatchChanges{Replaces: order.ID(), Cancels: []domain.OrderID{order.ID()}}); !errors.Is(err, ErrDuplicateCancel) {
			t.Fatalf("error = %v, want %v", err, ErrDuplicateCancel)
		}
		if err := book.ApplyChanges(MatchChanges{Replaces: order.ID()}); err != nil {
			t.Fatal(err)
		}
		if _, exists := book.Order(order.ID()); exists {
			t.Fatal("order still resting")
		}
		if err := book.ApplyChanges(MatchChanges{Replaces: order.ID()}); !errors.Is(err, ErrOrderNotFound) {
			t.Fatalf("error = %v, want %v", err, ErrOrderNotFound)
		}
		if err := book.CheckInvariants(); err != nil {
			t.Fatal(err)
		}
	}
	if book.bids.len() != 0 || book.asks.len() != 0 {
		t.Fatalf("levels left: %d bids, %d asks", book.bids.len(), book.asks.len())
	}
}
