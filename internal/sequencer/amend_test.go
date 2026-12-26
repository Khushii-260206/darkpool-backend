package sequencer

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestSequencedAmend(t *testing.T) {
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
	for _, order := range []*domain.Order{
		limitOrder(t, symbol, 1, 1, domain.OrderSideBuy, 100, 5),
		limitOrder(t, symbol, 2, 2, domain.OrderSideSell, 110, 5),
	} {
		if _, err := sequencer.Execute(ctx, worker, order, testTime, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	price, err := domain.NewPrice(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 5)
	if err != nil {
		t.Fatal(err)
	}
	change := matching.Amendment{OrderID: 2, AccountID: 2, Price: price, Quantity: quantity}

	result, sequence, err := sequencer.Amend(ctx, worker, change, testTime, 0, 0, nil)
	if err != nil || sequence != 3 || len(result.Trades) != 1 {
		t.Fatalf("Amend() = %+v, %d, %v", result, sequence, err)
	}
	if result.Trades[0].Sequence() != 3 || result.Trades[0].ID() != 1 || sequencer.LastTradeID() != 1 {
		t.Fatalf("trade = %+v, last trade ID = %d", result.Trades[0], sequencer.LastTradeID())
	}
	_, sequence, err = sequencer.Amend(ctx, worker, change, testTime, 0, 0, nil)
	if !errors.Is(err, matching.ErrOrderNotOpen) || sequence != 4 {
		t.Fatalf("repeat Amend() = %d, %v", sequence, err)
	}
	if _, _, err := sequencer.Amend(ctx, worker, change, time.Time{}, 0, 0, nil); !errors.Is(err, ErrInvalidExecutedAt) {
		t.Fatalf("zero time error = %v", err)
	}
	if _, _, err := sequencer.Amend(ctx, nil, change, testTime, 0, 0, nil); !errors.Is(err, ErrNilExecutor) {
		t.Fatalf("nil target error = %v", err)
	}
	var missing *Sequencer
	if _, _, err := missing.Amend(ctx, worker, change, testTime, 0, 0, nil); !errors.Is(err, ErrNilSequencer) {
		t.Fatalf("nil sequencer error = %v", err)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, sequence, err = sequencer.Amend(ctx, worker, change, testTime, 0, 0, nil); !errors.Is(err, matching.ErrWorkerClosed) || sequence != 0 {
		t.Fatalf("closed Amend() = %d, %v", sequence, err)
	}
	if got := sequencer.LastSequence(); got != 4 {
		t.Fatalf("LastSequence() = %d, want 4", got)
	}
}
