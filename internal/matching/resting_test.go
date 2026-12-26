package matching

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func resting(t *testing.T, book *orderbook.OrderBook, order *domain.Order) orderbook.OrderSnapshot {
	t.Helper()
	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatalf("order %d is not resting in the book", order.ID())
	}
	return snapshot
}
