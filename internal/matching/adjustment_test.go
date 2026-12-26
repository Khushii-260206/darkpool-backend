package matching

import (
	"context"
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

type expectedAdjustment struct {
	id        domain.OrderID
	status    domain.OrderStatus
	quantity  int64
	remaining int64
	released  int64
}

func checkAdjustments(t *testing.T, got []Adjustment, want []expectedAdjustment) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("adjustments = %+v, want %+v", got, want)
	}
	for i, adjustment := range got {
		actual := expectedAdjustment{
			id:        adjustment.Order.ID,
			status:    adjustment.Order.Status,
			quantity:  adjustment.Order.Quantity.Units(),
			remaining: adjustment.Order.RemainingQuantity,
			released:  adjustment.ReleasedUnits,
		}
		if actual != want[i] {
			t.Fatalf("adjustment %d = %+v, want %+v", i, actual, want[i])
		}
	}
}

func TestProcessDetailedReportsOwnOrderChanges(t *testing.T) {
	cases := []struct {
		name     string
		mode     SelfTradePrevention
		quantity int64
		want     func(first, second domain.OrderID) []expectedAdjustment
		wantErr  error
	}{
		{"cancel newest changes nothing resting", SelfTradeCancelNewest, 700, func(_, _ domain.OrderID) []expectedAdjustment { return nil }, ErrSelfTrade},
		{"cancel oldest reports each cancel", SelfTradeCancelOldest, 700, func(first, second domain.OrderID) []expectedAdjustment {
			return []expectedAdjustment{
				{first, domain.OrderStatusCancelled, 500, 500, 500},
				{second, domain.OrderStatusCancelled, 500, 500, 500},
			}
		}, nil},
		{"decrement both reports cancel then reduction", SelfTradeDecrementBoth, 700, func(first, second domain.OrderID) []expectedAdjustment {
			return []expectedAdjustment{
				{first, domain.OrderStatusCancelled, 500, 500, 500},
				{second, domain.OrderStatusOpen, 300, 300, 200},
			}
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, owner, _ := newMatchingTestSetup(t)
			engine, err := NewEngine(book, WithSelfTradePrevention(tc.mode))
			if err != nil {
				t.Fatal(err)
			}
			first := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
			second := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
			processMatchingOrder(t, engine, first)
			processMatchingOrder(t, engine, second)

			taker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, tc.quantity)
			result, err := engine.ProcessDetailed(taker, newMatchingTestExecution())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			checkAdjustments(t, result.Adjustments, tc.want(first.ID(), second.ID()))
			for _, adjustment := range result.Adjustments {
				snapshot, resting := book.GetOrderSnapshot(adjustment.Order.ID)
				if resting != (adjustment.Order.Status != domain.OrderStatusCancelled) {
					t.Fatalf("order %d resting = %v", adjustment.Order.ID, resting)
				}
				if resting && snapshot != adjustment.Order {
					t.Fatalf("snapshot = %+v, reported %+v", snapshot, adjustment.Order)
				}
			}
		})
	}
}

func TestAmendReportsOwnOrderChanges(t *testing.T) {
	symbol, book, owner, _ := newMatchingTestSetup(t)
	engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeCancelOldest))
	if err != nil {
		t.Fatal(err)
	}
	ask := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 101_000, 500)
	bid := newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 500)
	processMatchingOrder(t, engine, ask)
	processMatchingOrder(t, engine, bid)

	result, err := engine.Amend(amendment(t, symbol, bid.ID(), owner, 101_000, 500), newMatchingTestExecution())
	if err != nil {
		t.Fatal(err)
	}
	checkAdjustments(t, result.Adjustments, []expectedAdjustment{{ask.ID(), domain.OrderStatusCancelled, 500, 500, 500}})
}

func TestWorkerSubmitDetailed(t *testing.T) {
	symbol, book, owner, _ := newMatchingTestSetup(t)
	engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeCancelOldest))
	if err != nil {
		t.Fatal(err)
	}
	worker, err := NewWorker(engine, 4)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := worker.SubmitDetailed(ctx, nil, newMatchingTestExecution()); !errors.Is(err, ErrNilOrder) {
		t.Fatalf("nil order error = %v", err)
	}
	ask := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	if _, err := worker.SubmitDetailed(ctx, ask, newMatchingTestExecution()); err != nil {
		t.Fatal(err)
	}
	bid := newMatchingTestOrder(t, symbol, owner, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 500)
	result, err := worker.SubmitDetailed(ctx, bid, newMatchingTestExecution())
	if err != nil {
		t.Fatal(err)
	}
	checkAdjustments(t, result.Adjustments, []expectedAdjustment{{ask.ID(), domain.OrderStatusCancelled, 500, 500, 500}})
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.SubmitDetailed(ctx, bid, newMatchingTestExecution()); !errors.Is(err, ErrWorkerClosed) {
		t.Fatalf("error after close = %v", err)
	}
}
