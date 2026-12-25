package matching

import (
	"context"
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestValidateMakerSnapshotRejectsCorruptMakers(t *testing.T) {
	symbol, _, accountA, accountB := newMatchingTestSetup(t)
	incoming := newMatchingTestOrder(t, symbol, accountA, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 100)
	price, err := domain.NewPrice(symbol, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	valid := orderbook.OrderSnapshot{
		ID:                1,
		AccountID:         accountB,
		Symbol:            symbol,
		Side:              domain.OrderSideSell,
		Type:              domain.OrderTypeLimit,
		Price:             price,
		HasPrice:          true,
		RemainingQuantity: 100,
		Status:            domain.OrderStatusOpen,
	}
	if err := validateMakerSnapshot(valid, incoming); err != nil {
		t.Fatalf("valid maker rejected: %v", err)
	}

	cases := map[string]func(*orderbook.OrderSnapshot){
		"terminal status": func(s *orderbook.OrderSnapshot) { s.Status = domain.OrderStatusFilled },
		"market type":     func(s *orderbook.OrderSnapshot) { s.Type = domain.OrderTypeMarket },
		"same side":       func(s *orderbook.OrderSnapshot) { s.Side = domain.OrderSideBuy },
		"invalid side":    func(s *orderbook.OrderSnapshot) { s.Side = 0 },
		"other symbol":    func(s *orderbook.OrderSnapshot) { s.Symbol = domain.Symbol{} },
		"no price":        func(s *orderbook.OrderSnapshot) { s.HasPrice = false },
		"nothing left":    func(s *orderbook.OrderSnapshot) { s.RemainingQuantity = 0 },
		"off lot":         func(s *orderbook.OrderSnapshot) { s.RemainingQuantity = 150 },
	}
	for name, corrupt := range cases {
		t.Run(name, func(t *testing.T) {
			maker := valid
			corrupt(&maker)
			if err := validateMakerSnapshot(maker, incoming); !errors.Is(err, ErrInvalidMakerOrder) {
				t.Fatalf("error = %v, want %v", err, ErrInvalidMakerOrder)
			}
		})
	}
	if err := validateMakerSnapshot(valid, nil); !errors.Is(err, ErrInvalidMakerOrder) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidMakerOrder)
	}
}

func TestWorkerReadErrors(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	worker, err := NewWorker(newMatchingTestEngine(t, book), 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := worker.Depth(ctx, 0); !errors.Is(err, orderbook.ErrInvalidDepthLimit) {
		t.Errorf("Depth(0) error = %v, want %v", err, orderbook.ErrInvalidDepthLimit)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := worker.Depth(cancelled, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("Depth() error = %v, want %v", err, context.Canceled)
	}
	var missingContext context.Context
	if err := worker.CheckInvariants(missingContext); !errors.Is(err, ErrNilContext) {
		t.Errorf("CheckInvariants() error = %v, want %v", err, ErrNilContext)
	}
	var missing *Worker
	if err := missing.CheckInvariants(ctx); !errors.Is(err, ErrNilWorker) {
		t.Errorf("CheckInvariants() error = %v, want %v", err, ErrNilWorker)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Depth(ctx, 1); !errors.Is(err, ErrWorkerClosed) {
		t.Errorf("Depth() error = %v, want %v", err, ErrWorkerClosed)
	}
}
