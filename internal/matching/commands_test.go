package matching

import (
	"context"
	"errors"
	"sync"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestWorkerCancel(t *testing.T) {
	symbol, book, owner, other := newMatchingTestSetup(t)
	worker, err := NewWorker(newMatchingTestEngine(t, book), 4)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	maker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	if _, err := worker.Submit(ctx, maker, newMatchingTestExecution()); err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, other, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 200)
	if _, err := worker.Submit(ctx, taker, newMatchingTestExecution()); err != nil {
		t.Fatal(err)
	}

	if _, err := worker.Cancel(ctx, maker.ID(), other); !errors.Is(err, ErrOrderNotOpen) {
		t.Fatalf("cancel by another account error = %v, want %v", err, ErrOrderNotOpen)
	}
	cancelled, err := worker.Cancel(ctx, maker.ID(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.OrderStatusCancelled || cancelled.FilledUnits != 200 || cancelled.RemainingQuantity != 300 {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	for name, id := range map[string]domain.OrderID{"repeat": maker.ID(), "unknown": 1 << 40} {
		if _, err := worker.Cancel(ctx, id, owner); !errors.Is(err, ErrOrderNotOpen) {
			t.Errorf("%s cancel error = %v, want %v", name, err, ErrOrderNotOpen)
		}
	}
	if _, err := worker.Cancel(ctx, taker.ID(), other); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("filled cancel error = %v, want %v", err, ErrOrderNotOpen)
	}
	if depth, err := worker.Depth(ctx, 1); err != nil || len(depth.Asks) != 0 {
		t.Fatalf("Depth() = %+v, %v; want empty asks", depth, err)
	}
	if err := worker.CheckInvariants(ctx); err != nil {
		t.Fatal(err)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Cancel(ctx, maker.ID(), owner); !errors.Is(err, ErrWorkerClosed) {
		t.Fatalf("cancel after close error = %v, want %v", err, ErrWorkerClosed)
	}
}

func TestWorkerCancelRacesWithSubmit(t *testing.T) {
	symbol, book, owner, other := newMatchingTestSetup(t)
	worker, err := NewWorker(newMatchingTestEngine(t, book), 8)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for range 100 {
		maker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 100)
		if _, err := worker.Submit(ctx, maker, newMatchingTestExecution()); err != nil {
			t.Fatal(err)
		}
		taker := newMatchingTestOrder(t, symbol, other, domain.OrderSideBuy, domain.OrderTypeMarket, 0, 100)
		execution := newMatchingTestExecution()
		var group sync.WaitGroup
		var filled int
		var submitErr, cancelErr error
		group.Go(func() {
			trades, err := worker.Submit(ctx, taker, execution)
			filled, submitErr = len(trades), err
		})
		group.Go(func() {
			_, cancelErr = worker.Cancel(ctx, maker.ID(), owner)
		})
		group.Wait()
		if submitErr != nil {
			t.Fatal(submitErr)
		}
		cancelled := cancelErr == nil
		if cancelled == (filled == 1) {
			t.Fatalf("filled = %d, cancel error = %v; want exactly one winner", filled, cancelErr)
		}
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestEngineHaltAndResume(t *testing.T) {
	symbol, book, owner, other := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	maker := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	processMatchingOrder(t, engine, maker)

	for _, status := range []domain.SymbolStatus{domain.SymbolStatusHalted, domain.SymbolStatusDisabled} {
		if err := engine.SetStatus(status); err != nil {
			t.Fatal(err)
		}
		rejected := newMatchingTestOrder(t, symbol, other, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 100)
		if _, err := engine.Process(rejected, newMatchingTestExecution()); !errors.Is(err, domain.ErrSymbolNotTrading) {
			t.Fatalf("Process() error = %v, want %v", err, domain.ErrSymbolNotTrading)
		}
		if rejected.Status() != domain.OrderStatusNew {
			t.Fatalf("rejected order status = %d, want new", rejected.Status())
		}
	}
	if err := engine.SetStatus(domain.SymbolStatusTrading); err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, other, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 100)
	if trades := processMatchingOrder(t, engine, taker); len(trades) != 1 {
		t.Fatalf("trades = %d, want 1", len(trades))
	}
	if err := engine.SetStatus(domain.SymbolStatusHalted); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Cancel(maker.ID(), owner); err != nil {
		t.Fatalf("Cancel() while halted error = %v", err)
	}
}
