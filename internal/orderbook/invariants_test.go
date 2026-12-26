package orderbook

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestOrderBookCheckInvariantsAcceptsEmptyBook(t *testing.T) {
	if err := newTestOrderBook(t).CheckInvariants(); err != nil {
		t.Error(err)
	}
}

func TestOrderBookCheckInvariantsDetectsCorruption(t *testing.T) {
	cases := []struct {
		name    string
		corrupt func(t *testing.T, book *OrderBook, bid *domain.Order)
	}{
		{"crossed book", func(t *testing.T, book *OrderBook, _ *domain.Order) {
			addDepthOrder(t, book, domain.OrderSideBuy, 102_000, 100)
		}},
		{"locked book", func(t *testing.T, book *OrderBook, _ *domain.Order) {
			addDepthOrder(t, book, domain.OrderSideSell, 99_000, 100)
		}},
		{"empty level", func(_ *testing.T, book *OrderBook, bid *domain.Order) {
			book.bids.at(0).removeOrder(bid.ID())
		}},
		{"levels out of order", func(_ *testing.T, book *OrderBook, _ *domain.Order) {
			nodes := book.bids.nodes()
			nodes[0].level, nodes[1].level = nodes[1].level, nodes[0].level
		}},
		{"level missing from price map", func(_ *testing.T, book *OrderBook, _ *domain.Order) {
			delete(book.bidLevels, 99_000)
		}},
		{"price map points elsewhere", func(_ *testing.T, book *OrderBook, _ *domain.Order) {
			book.bidLevels[99_000] = book.bidLevels[98_000]
		}},
		{"order missing from index", func(_ *testing.T, book *OrderBook, bid *domain.Order) {
			delete(book.orders, bid.ID())
		}},
		{"index holds an extra order", func(_ *testing.T, book *OrderBook, bid *domain.Order) {
			book.orders[bid.ID()+1_000_000] = book.orders[bid.ID()]
		}},
		{"index holds a different copy", func(_ *testing.T, book *OrderBook, bid *domain.Order) {
			copied := *book.orders[bid.ID()]
			book.orders[bid.ID()] = &copied
		}},
		{"cancelled order still resting", func(t *testing.T, book *OrderBook, bid *domain.Order) {
			if err := book.orders[bid.ID()].Cancel(); err != nil {
				t.Fatal(err)
			}
		}},
		{"order on the wrong level", func(t *testing.T, book *OrderBook, bid *domain.Order) {
			moved, _ := book.bids.at(0).removeOrder(bid.ID())
			book.bids.at(1).orders.PushBack(moved)
			addDepthOrder(t, book, domain.OrderSideBuy, 99_000, 100)
		}},
		{"order listed twice", func(_ *testing.T, book *OrderBook, bid *domain.Order) {
			book.bids.at(0).orders.PushBack(book.orders[bid.ID()])
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			book := newTestOrderBook(t)
			bid := addDepthOrder(t, book, domain.OrderSideBuy, 99_000, 100)
			addDepthOrder(t, book, domain.OrderSideBuy, 98_000, 100)
			addDepthOrder(t, book, domain.OrderSideSell, 101_000, 100)
			if err := book.CheckInvariants(); err != nil {
				t.Fatalf("healthy book: %v", err)
			}

			tc.corrupt(t, book, bid)

			if err := book.CheckInvariants(); !errors.Is(err, ErrBookInvariant) {
				t.Errorf("CheckInvariants() error = %v, want %v", err, ErrBookInvariant)
			}
		})
	}
}
