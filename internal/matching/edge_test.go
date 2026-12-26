package matching

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestNilReceiversAndArguments(t *testing.T) {
	ctx := context.Background()
	var engine *Engine
	if _, err := engine.Process(nil, ExecutionMetadata{}); !errors.Is(err, ErrNilOrderBook) {
		t.Errorf("Process() error = %v", err)
	}
	if _, err := engine.Cancel(1, 1); !errors.Is(err, ErrNilOrderBook) {
		t.Errorf("Cancel() error = %v", err)
	}
	if err := engine.SetStatus(domain.SymbolStatusHalted); !errors.Is(err, ErrNilOrderBook) {
		t.Errorf("SetStatus() error = %v", err)
	}
	_, book, _, _ := newMatchingTestSetup(t)
	if _, err := newMatchingTestEngine(t, book).Process(nil, newMatchingTestExecution()); !errors.Is(err, ErrNilOrder) {
		t.Errorf("Process(nil) error = %v", err)
	}
	var worker *Worker
	if _, err := worker.Submit(ctx, nil, ExecutionMetadata{}); !errors.Is(err, ErrNilWorker) {
		t.Errorf("Submit() error = %v", err)
	}
	if err := worker.SetStatus(ctx, domain.SymbolStatusHalted); !errors.Is(err, ErrNilWorker) {
		t.Errorf("worker SetStatus() error = %v", err)
	}
	if _, err := worker.Depth(ctx, 1); !errors.Is(err, ErrNilWorker) {
		t.Errorf("Depth() error = %v", err)
	}
	if err := worker.Close(); !errors.Is(err, ErrNilWorker) {
		t.Errorf("Close() error = %v", err)
	}
}

func TestWorkerStatusAndCancelledContext(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	worker, err := NewWorker(newMatchingTestEngine(t, book), 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := worker.SetStatus(ctx, domain.SymbolStatusHalted); err != nil {
		t.Fatal(err)
	}
	if err := worker.SetStatus(ctx, 0); !errors.Is(err, domain.ErrInvalidSymbolStatus) {
		t.Fatalf("SetStatus(0) error = %v", err)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if err := worker.SetStatus(done, domain.SymbolStatusTrading); !errors.Is(err, context.Canceled) {
		t.Fatalf("SetStatus() error = %v", err)
	}
	if _, err := worker.Amend(done, Amendment{}, newMatchingTestExecution()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Amend() error = %v", err)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHaltedSymbolCannotBeResumed(t *testing.T) {
	book, err := orderbook.NewOrderBook(newRejectSymbol(t, "BTC", 0, domain.SymbolStatusHalted))
	if err != nil {
		t.Fatal(err)
	}
	if err := newMatchingTestEngine(t, book).SetStatus(domain.SymbolStatusTrading); !errors.Is(err, domain.ErrSymbolNotTrading) {
		t.Fatalf("SetStatus() error = %v", err)
	}
}

func TestInvalidExecutionMetadata(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	for name, change := range map[string]func(*ExecutionMetadata){
		"trade ID":  func(m *ExecutionMetadata) { m.FirstTradeID = 0 },
		"timestamp": func(m *ExecutionMetadata) { m.ExecutedAt = time.Time{} },
		"taker fee": func(m *ExecutionMetadata) { m.TakerFee = -1 },
		"maker fee": func(m *ExecutionMetadata) { m.MakerFee = -1 },
	} {
		execution := newMatchingTestExecution()
		change(&execution)
		if _, err := engine.Amend(Amendment{}, execution); !errors.Is(err, ErrInvalidExecution) {
			t.Errorf("%s error = %v", name, err)
		}
	}
}

func TestTradeIDOverflowLeavesBookUnchanged(t *testing.T) {
	symbol, book, engine, _, _, other := twoAsks(t)
	before := bookState(t, book)
	taker := newMatchingTestOrder(t, symbol, other+1, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 1000)
	execution := newMatchingTestExecution()
	execution.FirstTradeID = math.MaxInt64
	if _, err := engine.Process(taker, execution); !errors.Is(err, ErrTradeIDOverflow) {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(before, bookState(t, book)) || taker.Status() != domain.OrderStatusNew {
		t.Fatal("state changed")
	}
}
