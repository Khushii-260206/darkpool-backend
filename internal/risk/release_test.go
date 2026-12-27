package risk

import (
	"errors"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func newEngine(t *testing.T, f fixture) *matching.Engine {
	t.Helper()
	book, err := orderbook.NewOrderBook(f.symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestReleaseAfterCancel(t *testing.T) {
	f := newFixture(t, 1_000, 10)
	f.depositBase(t, 10)
	engine := newEngine(t, f)
	execution := matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime}
	buy := f.order(t, 1, domain.OrderSideBuy, 100, 5)
	if _, err := f.reserver.ReserveBuy(f.owner, buy); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Process(buy, execution); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserver.Release(orderbook.SnapshotOf(*buy)); !errors.Is(err, ErrOrderStillOpen) {
		t.Fatalf("open order error = %v", err)
	}

	canceled, err := engine.Cancel(1, f.owner.ID())
	if err != nil {
		t.Fatal(err)
	}
	released, err := f.reserver.Release(canceled)
	if err != nil || released.Amount.Units() != 501 {
		t.Fatalf("Release() = %+v, %v", released, err)
	}
	if _, exists := f.reserver.Reservation(1); exists {
		t.Error("reservation was kept")
	}
	f.assertFunds(t, 1_000, 0)

	if _, err := f.reserver.Release(canceled); !errors.Is(err, ErrNoReservation) {
		t.Errorf("repeat error = %v", err)
	}
	f.assertFunds(t, 1_000, 0)
}

func TestReleaseOrdersThatNeverRest(t *testing.T) {
	tests := []struct {
		name string
		end  func(t *testing.T, f fixture, order *domain.Order)
	}{
		{"market sell on an empty book", func(t *testing.T, f fixture, order *domain.Order) {
			execution := matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime}
			if _, err := newEngine(t, f).Process(order, execution); err != nil {
				t.Fatal(err)
			}
		}},
		{"rejected", func(t *testing.T, _ fixture, order *domain.Order) {
			if err := order.Reject(); err != nil {
				t.Fatal(err)
			}
		}},
		{"expired", func(t *testing.T, _ fixture, order *domain.Order) {
			if err := order.Open(); err != nil {
				t.Fatal(err)
			}
			if err := order.Expire(); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, 0, 0)
			f.depositBase(t, 10)
			order := f.order(t, 1, domain.OrderSideSell, 0, 4)
			if _, err := f.reserver.ReserveSell(f.owner, order); err != nil {
				t.Fatal(err)
			}
			tt.end(t, f, order)
			if _, err := f.reserver.Release(orderbook.SnapshotOf(*order)); err != nil {
				t.Fatal(err)
			}
			f.assertBase(t, 10, 0)
		})
	}
}

func TestReleaseRejections(t *testing.T) {
	f := newFixture(t, 100, 0)
	order := f.order(t, 1, domain.OrderSideBuy, 10, 1)
	if _, err := f.reserver.ReserveBuy(f.owner, order); err != nil {
		t.Fatal(err)
	}
	snapshot := orderbook.SnapshotOf(*order)
	snapshot.Status = domain.OrderStatusFilled
	if _, err := f.reserver.Release(snapshot); !errors.Is(err, ErrOrderStillOpen) {
		t.Errorf("filled error = %v", err)
	}
	snapshot.Status, snapshot.AccountID = domain.OrderStatusCancelled, 99
	if _, err := f.reserver.Release(snapshot); !errors.Is(err, ErrAccountMismatch) {
		t.Errorf("account error = %v", err)
	}
	f.assertFunds(t, 90, 10)

	var missing *Reserver
	if _, err := missing.Release(snapshot); !errors.Is(err, ErrNilReserver) {
		t.Errorf("nil error = %v", err)
	}
}

func TestHeldReturnsExactlyOverRandomReservations(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	f := newFixture(t, 1_000_000, 37)
	open := make([]*domain.Order, 0)
	var held int64
	for id := domain.OrderID(1); id <= 2_000; id++ {
		order := f.order(t, id, domain.OrderSideBuy, 1+random.Int64N(500), 1+random.Int64N(20))
		reservation, err := f.reserver.ReserveBuy(f.owner, order)
		switch {
		case err == nil:
			held += reservation.Amount.Units()
			open = append(open, order)
		case !errors.Is(err, domain.ErrInsufficientAvailable):
			t.Fatal(err)
		}
		if len(open) > 0 && random.IntN(2) == 0 {
			i := random.IntN(len(open))
			snapshot := orderbook.SnapshotOf(*open[i])
			snapshot.Status = domain.OrderStatusCancelled
			released, err := f.reserver.Release(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			held -= released.Amount.Units()
			open = append(open[:i], open[i+1:]...)
		}
		f.assertFunds(t, 1_000_000-held, held)
	}
}
