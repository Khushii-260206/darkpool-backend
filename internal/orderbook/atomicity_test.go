package orderbook

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestOrderBookApplyMatchFailureAfterKFillsLeavesBookUnchanged(t *testing.T) {
	const makerCount = 5

	for k := 0; k <= makerCount; k++ {
		for _, failure := range []string{"unknown order", "overfill", "duplicate fill", "rejected resting order"} {
			if failure == "duplicate fill" && k == 0 {
				continue
			}
			if failure == "overfill" && k == makerCount {
				continue
			}
			t.Run(fmt.Sprintf("%s/k=%d", failure, k), func(t *testing.T) {
				book := newTestOrderBook(t)
				symbol := book.Symbol()

				var makers []*domain.Order
				for i := range makerCount {
					maker := newOrderBookTestOrder(t, symbol, int64(100_000+1000*(i/2)), domain.OrderSideSell)
					if err := book.AddOrder(maker); err != nil {
						t.Fatal(err)
					}
					makers = append(makers, maker)
				}

				var fills []Fill
				for _, maker := range makers[:k] {
					fills = append(fills, Fill{OrderID: maker.ID(), Quantity: maker.Quantity()})
				}

				resting := newOrderBookTestOrder(t, symbol, 99_000, domain.OrderSideBuy)
				var want error
				switch failure {
				case "unknown order":
					fills = append(fills, Fill{OrderID: resting.ID(), Quantity: resting.Quantity()})
					want = ErrOrderNotFound
				case "overfill":
					tooMuch, err := domain.NewQuantity(symbol, makers[k].Quantity().Units()+int64(symbol.LotSize()))
					if err != nil {
						t.Fatal(err)
					}
					fills = append(fills, Fill{OrderID: makers[k].ID(), Quantity: tooMuch})
					want = domain.ErrOrderOverfill
				case "duplicate fill":
					fills = append(fills, fills[0])
					want = ErrDuplicateFill
				case "rejected resting order":
					resting = newOrderBookTestIncomingOrder(t, symbol, 99_000, domain.OrderSideBuy)
					want = ErrInvalidRestingStatus
				}

				before := restingSnapshots(t, book)

				if err := book.ApplyMatch(fills, resting); !errors.Is(err, want) {
					t.Fatalf("ApplyMatch() error = %v, want %v", err, want)
				}
				if got := restingSnapshots(t, book); !reflect.DeepEqual(got, before) {
					t.Errorf("book changed:\n got %+v\nwant %+v", got, before)
				}
			})
		}
	}
}

func restingSnapshots(t *testing.T, o *OrderBook) []OrderSnapshot {
	t.Helper()
	var snapshots []OrderSnapshot
	for _, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		err := o.WalkOpposingOrders(side, func(order OrderSnapshot) (bool, error) {
			indexed, ok := o.GetOrderSnapshot(order.ID)
			if !ok || !reflect.DeepEqual(indexed, order) {
				t.Fatalf("order %d: index and price level disagree", order.ID)
			}
			snapshots = append(snapshots, order)
			return true, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return snapshots
}
