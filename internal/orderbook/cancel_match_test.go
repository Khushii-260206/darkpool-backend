package orderbook

import (
	"errors"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestOrderBookApplyChangesWithCancelsIsAllOrNothing(t *testing.T) {
	cases := []struct {
		name    string
		cancels func(first, second domain.OrderID) []domain.OrderID
		want    error
	}{
		{"unknown order", func(_, second domain.OrderID) []domain.OrderID {
			return []domain.OrderID{second, second + 1_000_000}
		}, ErrOrderNotFound},
		{"cancelled twice", func(_, second domain.OrderID) []domain.OrderID {
			return []domain.OrderID{second, second}
		}, ErrDuplicateCancel},
		{"filled and cancelled", func(first, _ domain.OrderID) []domain.OrderID {
			return []domain.OrderID{first}
		}, ErrDuplicateCancel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			book := newTestOrderBook(t)
			first := addDepthOrder(t, book, domain.OrderSideSell, 100_000, 500)
			second := addDepthOrder(t, book, domain.OrderSideSell, 101_000, 500)
			fill, err := domain.NewQuantity(book.Symbol(), 100)
			if err != nil {
				t.Fatal(err)
			}
			before := restingSnapshots(t, book)

			err = book.ApplyChanges(MatchChanges{
				Fills:   []Fill{{OrderID: first.ID(), Quantity: fill}},
				Cancels: tc.cancels(first.ID(), second.ID()),
			})

			if !errors.Is(err, tc.want) {
				t.Fatalf("ApplyChanges() error = %v, want %v", err, tc.want)
			}
			if got := restingSnapshots(t, book); !reflect.DeepEqual(got, before) {
				t.Errorf("book changed:\n got %+v\nwant %+v", got, before)
			}
		})
	}
}
