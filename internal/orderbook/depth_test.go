package orderbook

import (
	"errors"
	"math"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func addDepthOrder(t *testing.T, book *OrderBook, side domain.OrderSide, price, quantity int64) *domain.Order {
	t.Helper()
	order := newOrderBookTestOrderForAccount(t, book.Symbol(), domain.AccountID(1), price, side, quantity)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	return order
}

func assertDepthLevels(t *testing.T, got []DepthLevel, want [][3]int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("level count = %d, want %d", len(got), len(want))
	}
	for i, level := range got {
		actual := [3]int64{level.Price.Units(), level.Quantity, int64(level.OrderCount)}
		if actual != want[i] {
			t.Errorf("level %d = %v, want %v", i, actual, want[i])
		}
	}
}

func TestOrderBookDepthAggregatesBestLevelsFirst(t *testing.T) {
	book := newTestOrderBook(t)
	addDepthOrder(t, book, domain.OrderSideBuy, 98_000, 100)
	first := addDepthOrder(t, book, domain.OrderSideBuy, 99_000, 500)
	addDepthOrder(t, book, domain.OrderSideBuy, 99_000, 200)
	addDepthOrder(t, book, domain.OrderSideBuy, 97_000, 100)
	addDepthOrder(t, book, domain.OrderSideSell, 102_000, 300)
	addDepthOrder(t, book, domain.OrderSideSell, 101_000, 400)

	fill, err := domain.NewQuantity(book.Symbol(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.ApplyOrderFill(first.ID(), fill); err != nil {
		t.Fatal(err)
	}

	depth, err := book.Depth(2)
	if err != nil {
		t.Fatalf("Depth() error = %v", err)
	}
	assertDepthLevels(t, depth.Bids, [][3]int64{{99_000, 600, 2}, {98_000, 100, 1}})
	assertDepthLevels(t, depth.Asks, [][3]int64{{101_000, 400, 1}, {102_000, 300, 1}})

	full, err := book.Depth(math.MaxInt)
	if err != nil {
		t.Fatalf("Depth() error = %v", err)
	}
	if len(full.Bids) != 3 || len(full.Asks) != 2 {
		t.Errorf("full depth = %d bids and %d asks, want 3 and 2", len(full.Bids), len(full.Asks))
	}
	if err := book.CheckInvariants(); err != nil {
		t.Error(err)
	}
}

func TestOrderBookDepthIsDetachedFromBook(t *testing.T) {
	book := newTestOrderBook(t)
	order := addDepthOrder(t, book, domain.OrderSideBuy, 99_000, 500)
	before, err := book.Depth(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	assertDepthLevels(t, before.Bids, [][3]int64{{99_000, 500, 1}})

	after, err := book.Depth(1)
	if err != nil {
		t.Fatal(err)
	}
	assertDepthLevels(t, after.Bids, nil)
	assertDepthLevels(t, after.Asks, nil)
}

func TestOrderBookDepthRejectsNonPositiveLimit(t *testing.T) {
	book := newTestOrderBook(t)
	for _, limit := range []int{0, -1} {
		if _, err := book.Depth(limit); !errors.Is(err, ErrInvalidDepthLimit) {
			t.Errorf("Depth(%d) error = %v, want %v", limit, err, ErrInvalidDepthLimit)
		}
	}
}

func TestOrderBookDepthRejectsQuantityOverflow(t *testing.T) {
	book := newTestOrderBook(t)
	largest := int64(book.Symbol().MaxQuantity())
	addDepthOrder(t, book, domain.OrderSideBuy, 99_000, largest)
	addDepthOrder(t, book, domain.OrderSideBuy, 99_000, largest)

	if _, err := book.Depth(1); !errors.Is(err, ErrDepthOverflow) {
		t.Errorf("Depth() error = %v, want %v", err, ErrDepthOverflow)
	}
}
