package orderbook

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestReusedMemoryCarriesNoOldState(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	first := newOrderBookTestOrder(t, symbol, 100_000, domain.OrderSideBuy)
	if err := book.AddOrder(first); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := book.GetOrderSnapshot(first.ID())
	if err := book.CancelOrder(first.ID()); err != nil {
		t.Fatal(err)
	}
	if len(book.free) != 1 || len(book.spare) != 1 || len(book.bids.free) != 1 {
		t.Fatalf("pooled orders = %d, levels = %d, nodes = %d", len(book.free), len(book.spare), len(book.bids.free))
	}

	second := newOrderBookTestOrder(t, symbol, 101_000, domain.OrderSideSell)
	if err := book.AddOrder(second); err != nil {
		t.Fatal(err)
	}
	level, _ := book.asks.first()
	if level.Price().Units() != 101_000 || level.OrderCount() != 1 || len(level.index) != 1 || len(book.free) != 0 || len(book.spare) != 0 {
		t.Fatalf("level = %d with %d orders", level.Price().Units(), level.OrderCount())
	}
	if snapshot.ID != first.ID() || snapshot.Price.Units() != 100_000 || first.Status() != domain.OrderStatusOpen {
		t.Fatalf("earlier copies changed: %+v", snapshot)
	}
	if err := book.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func TestPoolsStayBounded(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	ids := []domain.OrderID{}
	for i := range maxPooled + 10 {
		order := newOrderBookTestOrder(t, symbol, int64(1+i)*1000, domain.OrderSideBuy)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, order.ID())
	}
	for _, id := range ids {
		if err := book.CancelOrder(id); err != nil {
			t.Fatal(err)
		}
	}
	if len(book.free) != maxPooled || len(book.spare) != maxPooled || len(book.bids.free) != maxPooled {
		t.Fatalf("pooled orders = %d, levels = %d, nodes = %d", len(book.free), len(book.spare), len(book.bids.free))
	}
}
