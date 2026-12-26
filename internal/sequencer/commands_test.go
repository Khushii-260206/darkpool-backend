package sequencer

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestSequencedCancelAndStatus(t *testing.T) {
	symbol := testSymbol(t)
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := matching.NewWorker(engine, 4)
	if err != nil {
		t.Fatal(err)
	}
	sequencer, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := sequencer.Execute(ctx, worker, limitOrder(t, symbol, 1, 1, domain.OrderSideSell, 100, 5), testTime, 0, 0); err != nil {
		t.Fatal(err)
	}

	sequence, err := sequencer.SetSymbolStatus(ctx, worker, domain.SymbolStatusHalted)
	if err != nil || sequence != 2 {
		t.Fatalf("SetSymbolStatus() = %d, %v; want 2", sequence, err)
	}
	_, err = sequencer.Execute(ctx, worker, limitOrder(t, symbol, 2, 2, domain.OrderSideBuy, 100, 5), testTime, 0, 0)
	if !errors.Is(err, domain.ErrSymbolNotTrading) {
		t.Fatalf("Execute() error = %v, want %v", err, domain.ErrSymbolNotTrading)
	}
	snapshot, sequence, err := sequencer.Cancel(ctx, worker, 1, 1)
	if err != nil || sequence != 4 || snapshot.RemainingQuantity != 5 {
		t.Fatalf("Cancel() = %+v, %d, %v; want sequence 4", snapshot, sequence, err)
	}
	_, sequence, err = sequencer.Cancel(ctx, worker, 1, 1)
	if !errors.Is(err, matching.ErrOrderNotOpen) || sequence != 5 {
		t.Fatalf("repeat Cancel() = %d, %v; want 5, %v", sequence, err, matching.ErrOrderNotOpen)
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sequencer.Cancel(ctx, worker, 1, 1); !errors.Is(err, matching.ErrWorkerClosed) {
		t.Fatalf("Cancel() error = %v, want %v", err, matching.ErrWorkerClosed)
	}
	if _, err := sequencer.SetSymbolStatus(ctx, worker, domain.SymbolStatusTrading); !errors.Is(err, matching.ErrWorkerClosed) {
		t.Fatalf("SetSymbolStatus() error = %v, want %v", err, matching.ErrWorkerClosed)
	}
	if got := sequencer.LastSequence(); got != 5 {
		t.Fatalf("LastSequence() = %d, want 5", got)
	}
	if got := sequencer.LastTradeID(); got != 0 {
		t.Fatalf("LastTradeID() = %d, want 0", got)
	}
}

type panickingCanceller struct{}

func (panickingCanceller) Cancel(context.Context, domain.OrderID, domain.AccountID) (orderbook.OrderSnapshot, error) {
	return orderbook.OrderSnapshot{}, matching.ErrWorkerPanic
}

func TestSequencedCancelPanicHalts(t *testing.T) {
	sequencer, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, err := sequencer.Cancel(ctx, panickingCanceller{}, 1, 1); !errors.Is(err, ErrHalted) {
		t.Fatalf("Cancel() error = %v, want %v", err, ErrHalted)
	}
	healthy := &countingTarget{}
	if _, _, err := sequencer.Cancel(ctx, healthy, 1, 1); !errors.Is(err, ErrHalted) {
		t.Fatalf("Cancel() after halt error = %v, want %v", err, ErrHalted)
	}
	if _, err := sequencer.SetSymbolStatus(ctx, healthy, domain.SymbolStatusHalted); !errors.Is(err, ErrHalted) {
		t.Fatalf("SetSymbolStatus() after halt error = %v, want %v", err, ErrHalted)
	}
	if healthy.calls != 0 {
		t.Fatalf("target calls = %d, want 0", healthy.calls)
	}
}

type countingTarget struct{ calls int }

func (c *countingTarget) Cancel(context.Context, domain.OrderID, domain.AccountID) (orderbook.OrderSnapshot, error) {
	c.calls++
	return orderbook.OrderSnapshot{}, nil
}

func (c *countingTarget) SetStatus(context.Context, domain.SymbolStatus) error {
	c.calls++
	return nil
}

func TestSequencedCommandsRejectNilArguments(t *testing.T) {
	ctx := context.Background()
	var missing *Sequencer
	if _, _, err := missing.Cancel(ctx, &countingTarget{}, 1, 1); !errors.Is(err, ErrNilSequencer) {
		t.Errorf("Cancel() error = %v, want %v", err, ErrNilSequencer)
	}
	if _, err := missing.SetSymbolStatus(ctx, &countingTarget{}, domain.SymbolStatusHalted); !errors.Is(err, ErrNilSequencer) {
		t.Errorf("SetSymbolStatus() error = %v, want %v", err, ErrNilSequencer)
	}
	sequencer, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sequencer.Cancel(ctx, nil, 1, 1); !errors.Is(err, ErrNilExecutor) {
		t.Errorf("Cancel() error = %v, want %v", err, ErrNilExecutor)
	}
	if _, err := sequencer.SetSymbolStatus(ctx, nil, domain.SymbolStatusHalted); !errors.Is(err, ErrNilExecutor) {
		t.Errorf("SetSymbolStatus() error = %v, want %v", err, ErrNilExecutor)
	}
}

func TestSequencerAssignsUniqueSequencesConcurrently(t *testing.T) {
	sequencer, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	target := &countingTarget{}
	symbol := testSymbol(t)
	sequences := make([]int64, 100)
	var group sync.WaitGroup
	for i := range 50 {
		order := limitOrder(t, symbol, 1, 1, domain.OrderSideBuy, 100, 1)
		group.Go(func() {
			_, sequence, err := sequencer.Cancel(context.Background(), target, 1, 1)
			if err != nil {
				t.Error(err)
			}
			sequences[2*i] = sequence
		})
		group.Go(func() {
			exec := &fakeExecutor{}
			if _, err := sequencer.Execute(context.Background(), exec, order, testTime, 0, 0); err != nil {
				t.Error(err)
			}
			sequences[2*i+1] = exec.last.Sequence
		})
	}
	group.Wait()
	slices.Sort(sequences)
	for i, sequence := range sequences {
		if sequence != int64(i+1) {
			t.Fatalf("sorted sequences[%d] = %d, want %d", i, sequence, i+1)
		}
	}
	if got := sequencer.LastSequence(); got != 100 {
		t.Fatalf("LastSequence() = %d, want 100", got)
	}
}
