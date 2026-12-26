package sequencer

import (
	"context"
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

func TestExecuteReleasesSequenceWhenCommandNeverReachedEngine(t *testing.T) {
	for _, dropped := range []error{matching.ErrWorkerClosed, matching.ErrNilWorker, matching.ErrNilContext, matching.ErrNilOrder, context.Canceled, context.DeadlineExceeded} {
		seq, _ := New(5, 0)
		exec := &fakeExecutor{err: dropped}
		if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, dropped) {
			t.Fatalf("got %v, want %v", err, dropped)
		}
		if seq.LastSequence() != 5 {
			t.Errorf("%v: sequence = %d, want 5 (released)", dropped, seq.LastSequence())
		}
		exec.err = nil
		if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); err != nil {
			t.Fatal(err)
		}
		if exec.last.Sequence != 6 {
			t.Errorf("%v: next sequence = %d, want 6", dropped, exec.last.Sequence)
		}
	}
}

func TestExecuteHaltsAfterWorkerPanic(t *testing.T) {
	seq, _ := New(0, 0)
	exec := &fakeExecutor{err: matching.ErrWorkerPanic}
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrHalted) {
		t.Fatalf("got %v, want ErrHalted", err)
	}
	exec.err = nil
	calls := exec.calls
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrHalted) {
		t.Fatalf("after halt: got %v, want ErrHalted", err)
	}
	if exec.calls != calls {
		t.Error("halted sequencer must not call the executor")
	}
}

func TestExecuteHaltsAndAdvancesOnTradeIDMismatch(t *testing.T) {
	symbol := testSymbol(t)
	price, err := domain.NewPrice(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	qty, err := domain.NewQuantity(symbol, 1)
	if err != nil {
		t.Fatal(err)
	}
	trade, err := domain.NewTrade(domain.TradeID(500), symbol, 1, 10, 2, 11,
		domain.OrderSideBuy, price, qty, 0, 0, 1, 0, testTime)
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := New(0, 0)
	exec := &fakeExecutor{trades: []domain.Trade{trade}}
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrTradeIDMismatch) {
		t.Fatalf("got %v, want ErrTradeIDMismatch", err)
	}
	if seq.LastTradeID() != 1 {
		t.Errorf("trade ID counter = %d, want 1 (advanced past consumed IDs)", seq.LastTradeID())
	}
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrHalted) {
		t.Errorf("after mismatch: got %v, want ErrHalted", err)
	}
}
