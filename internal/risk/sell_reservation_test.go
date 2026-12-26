package risk

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func (f fixture) depositBase(t *testing.T, units int64) {
	t.Helper()
	amount, err := domain.NewAmount(f.symbol.BaseAsset(), units)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.balances.Deposit(account.Transfer{ExternalRef: "dep-base", Account: f.owner, Amount: amount}); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) assertBase(t *testing.T, available, held int64) {
	t.Helper()
	balance, _ := f.balances.Balance(f.owner.ID(), f.symbol.BaseAsset())
	if balance.Available().Units() != available || balance.Held().Units() != held {
		t.Fatalf("base balance = %d/%d, want %d/%d",
			balance.Available().Units(), balance.Held().Units(), available, held)
	}
}

func TestReserveSellHoldsBaseQuantity(t *testing.T) {
	for name, price := range map[string]int64{"limit": 100, "market": 0} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 1_000, 100)
			f.depositBase(t, 10)

			reservation, err := f.reserver.ReserveSell(f.owner, f.order(t, 7, domain.OrderSideSell, price, 6))
			if err != nil {
				t.Fatal(err)
			}
			if reservation.OrderID != 7 || reservation.AccountID != f.owner.ID() ||
				reservation.Amount.Units() != 6 || reservation.Amount.Asset() != f.symbol.BaseAsset() {
				t.Fatalf("reservation = %+v", reservation)
			}
			if stored, exists := f.reserver.Reservation(7); !exists || stored != reservation {
				t.Fatalf("Reservation() = %+v, %v", stored, exists)
			}
			f.assertBase(t, 4, 6)
			f.assertFunds(t, 1_000, 0)
		})
	}
}

func TestOversellIsRejectedBeforeTheBook(t *testing.T) {
	f := newFixture(t, 0, 0)
	f.depositBase(t, 10)
	book, err := orderbook.NewOrderBook(f.symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(order *domain.Order) error {
		if _, err := f.reserver.ReserveSell(f.owner, order); err != nil {
			return err
		}
		_, err := engine.Process(order, matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime})
		return err
	}

	if err := submit(f.order(t, 1, domain.OrderSideSell, 100, 6)); err != nil {
		t.Fatal(err)
	}
	err = submit(f.order(t, 2, domain.OrderSideSell, 100, 5))
	if !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("error = %v", err)
	}
	if code := matching.RejectCodeFor(err); code != matching.RejectInsufficientFunds {
		t.Errorf("reject code = %q", code)
	}
	if _, exists := book.GetOrderSnapshot(2); exists {
		t.Error("rejected order reached the book")
	}
	if _, exists := f.reserver.Reservation(2); exists {
		t.Error("rejected order has a reservation")
	}
	f.assertBase(t, 4, 6)
}

func TestReserveSellRejections(t *testing.T) {
	f := newFixture(t, 0, 0)
	sell := f.order(t, 1, domain.OrderSideSell, 1, 1)
	if _, err := f.reserver.ReserveSell(f.owner, sell); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Errorf("no funds error = %v", err)
	}
	if _, err := f.reserver.ReserveSell(f.owner, f.order(t, 1, domain.OrderSideBuy, 1, 1)); !errors.Is(err, ErrNotSellOrder) {
		t.Errorf("buy error = %v", err)
	}
	if _, err := f.reserver.ReserveSell(f.owner, nil); !errors.Is(err, ErrNilOrder) {
		t.Errorf("nil order error = %v", err)
	}
	f.depositBase(t, 5)
	if _, err := f.reserver.ReserveSell(f.owner, sell); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserver.ReserveSell(f.owner, sell); !errors.Is(err, ErrAlreadyReserved) {
		t.Errorf("repeat error = %v", err)
	}
	f.assertBase(t, 4, 1)

	var missing *Reserver
	if _, err := missing.ReserveSell(f.owner, sell); !errors.Is(err, ErrNilReserver) {
		t.Errorf("nil receiver error = %v", err)
	}
}
