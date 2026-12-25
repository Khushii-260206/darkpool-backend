package orderbook

import (
	"errors"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestOrderBookApplyChangesWithDecrements(t *testing.T) {
	book := newTestOrderBook(t)
	first := addDepthOrder(t, book, domain.OrderSideSell, 100_000, 500)
	second := addDepthOrder(t, book, domain.OrderSideSell, 100_000, 500)
	quantity := func(units int64) domain.Quantity {
		value, err := domain.NewQuantity(book.Symbol(), units)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}

	before := restingSnapshots(t, book)
	rejected := []struct {
		changes MatchChanges
		want    error
	}{
		{MatchChanges{Decrements: []Fill{{first.ID(), quantity(100)}, {second.ID(), quantity(500)}}}, domain.ErrInvalidOrderDecrement},
		{MatchChanges{Decrements: []Fill{{first.ID(), quantity(100)}, {first.ID(), quantity(100)}}}, ErrDuplicateCancel},
		{MatchChanges{Cancels: []domain.OrderID{first.ID()}, Decrements: []Fill{{first.ID(), quantity(100)}}}, ErrDuplicateCancel},
		{MatchChanges{Fills: []Fill{{first.ID(), quantity(100)}}, Decrements: []Fill{{first.ID(), quantity(100)}}}, ErrDuplicateCancel},
	}
	for i, tc := range rejected {
		if err := book.ApplyChanges(tc.changes); !errors.Is(err, tc.want) {
			t.Errorf("case %d: error = %v, want %v", i, err, tc.want)
		}
		if got := restingSnapshots(t, book); !reflect.DeepEqual(got, before) {
			t.Fatalf("case %d changed the book: %+v", i, got)
		}
	}

	if err := book.ApplyChanges(MatchChanges{Decrements: []Fill{{first.ID(), quantity(200)}}}); err != nil {
		t.Fatal(err)
	}
	after := restingSnapshots(t, book)
	if after[0].ID != first.ID() || after[0].RemainingQuantity != 300 || after[0].Quantity.Units() != 300 {
		t.Errorf("first order = %+v, want 300 left at the front", after[0])
	}
	if err := book.CheckInvariants(); err != nil {
		t.Error(err)
	}
}
