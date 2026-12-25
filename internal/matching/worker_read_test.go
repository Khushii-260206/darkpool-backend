package matching

import (
	"context"
	"errors"
	"sync"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestWorkerReadsRunAlongsideSubmits(t *testing.T) {
	symbol, book, _, _ := newMatchingTestSetup(t)
	price, err := domain.NewPrice(symbol, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := NewWorker(newMatchingTestEngine(t, book), 8)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	var group sync.WaitGroup
	group.Go(func() {
		for id := 1; id <= 100; id++ {
			order, err := domain.NewOrder(domain.OrderID(id), "client", 1, symbol, domain.OrderSideBuy, domain.OrderTypeLimit, domain.TimeInForceGTC, &price, quantity, false, int64(id), matchingTestTime)
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := worker.Submit(ctx, &order, newMatchingTestExecution()); err != nil {
				t.Error(err)
				return
			}
		}
	})
	group.Go(func() {
		for range 100 {
			if _, err := worker.Depth(ctx, 5); err != nil {
				t.Error(err)
				return
			}
			if err := worker.CheckInvariants(ctx); err != nil {
				t.Error(err)
				return
			}
		}
	})
	group.Wait()

	depth, err := worker.Depth(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(depth.Bids) != 1 || depth.Bids[0].OrderCount != 100 {
		t.Fatalf("depth = %+v, want one bid level with 100 orders", depth)
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Depth(ctx, 5); !errors.Is(err, ErrWorkerClosed) {
		t.Errorf("Depth() after Close error = %v, want %v", err, ErrWorkerClosed)
	}
	if err := worker.CheckInvariants(ctx); !errors.Is(err, ErrWorkerClosed) {
		t.Errorf("CheckInvariants() after Close error = %v, want %v", err, ErrWorkerClosed)
	}
}
