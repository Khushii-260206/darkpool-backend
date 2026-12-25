package sequencer

import (
	"context"
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestExecuteKeepsTradesMadeBeforeSelfTrade(t *testing.T) {
	symbol := testSymbol(t)
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	for _, maker := range []*domain.Order{
		limitOrder(t, symbol, 1, 2, domain.OrderSideSell, 100, 5),
		limitOrder(t, symbol, 2, 1, domain.OrderSideSell, 101, 5),
	} {
		if err := maker.Open(); err != nil {
			t.Fatal(err)
		}
		if err := book.AddOrder(maker); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := matching.NewWorker(engine, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Error(err)
		}
	}()
	seq, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	taker := limitOrder(t, symbol, 3, 1, domain.OrderSideBuy, 101, 10)
	trades, err := seq.Execute(context.Background(), worker, taker, testTime, 0, 0)

	if !errors.Is(err, matching.ErrSelfTrade) {
		t.Fatalf("Execute() error = %v, want %v", err, matching.ErrSelfTrade)
	}
	if len(trades) != 1 || trades[0].ID() != 1 {
		t.Fatalf("trades = %v, want one trade with ID 1", trades)
	}
	if seq.LastSequence() != 1 || seq.LastTradeID() != 1 {
		t.Errorf("state = %d, %d; want 1, 1", seq.LastSequence(), seq.LastTradeID())
	}
}
