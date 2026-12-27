package risk

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestInactiveAccountCanOnlyShrinkAnOrder(t *testing.T) {
	changes := map[string]func(*domain.Account) error{
		"suspended": (*domain.Account).Suspend,
		"closed":    (*domain.Account).Close,
	}
	for name, deactivate := range changes {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 1_000, 0)
			order := f.order(t, 1, domain.OrderSideBuy, 100, 5)
			if _, err := f.reserver.ReserveBuy(f.owner, order); err != nil {
				t.Fatal(err)
			}
			if err := order.Open(); err != nil {
				t.Fatal(err)
			}
			owner := f.owner
			if err := deactivate(&owner); err != nil {
				t.Fatal(err)
			}
			open := orderbook.SnapshotOf(*order)

			larger := open
			larger.RemainingQuantity = 9
			cheaper := open
			price, err := domain.NewPrice(f.symbol, 90)
			if err != nil {
				t.Fatal(err)
			}
			cheaper.Price = price
			for change, snapshot := range map[string]orderbook.OrderSnapshot{"larger": larger, "new price": cheaper} {
				if err := f.reserver.Resize(owner, snapshot); !errors.Is(err, ErrAccountNotActive) {
					t.Errorf("%s error = %v", change, err)
				}
			}
			f.assertFunds(t, 500, 500)

			smaller := open
			smaller.RemainingQuantity = 2
			if err := f.reserver.Resize(owner, smaller); err != nil {
				t.Fatal(err)
			}
			f.assertFunds(t, 800, 200)
		})
	}
}

func TestResizeNeedsTheOwner(t *testing.T) {
	f := newFixture(t, 1_000, 0)
	order := f.order(t, 1, domain.OrderSideBuy, 100, 5)
	if _, err := f.reserver.ReserveBuy(f.owner, order); err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	other, err := domain.NewAccountAt(2, testTime)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := orderbook.SnapshotOf(*order)
	if err := f.reserver.Resize(other, snapshot); !errors.Is(err, ErrAccountMismatch) {
		t.Errorf("other account error = %v", err)
	}
	if err := f.reserver.Resize(domain.Account{}, snapshot); !errors.Is(err, ErrInvalidAccount) {
		t.Errorf("zero account error = %v", err)
	}
	f.assertFunds(t, 500, 500)
}

func TestRiskErrorsHaveRejectCodes(t *testing.T) {
	tests := map[error]matching.RejectCode{
		ErrAccountNotActive:    matching.RejectAccountNotActive,
		ErrAccountMismatch:     matching.RejectInvalidAccount,
		ErrInvalidAccount:      matching.RejectInvalidAccount,
		ErrAlreadyReserved:     matching.RejectDuplicateOrder,
		ErrReservationOverflow: matching.RejectNotionalTooLarge,
		ErrNotNewOrder:         matching.RejectInvalidOrderStatus,
	}
	for err, want := range tests {
		if got := matching.RejectCodeFor(err); got != want {
			t.Errorf("RejectCodeFor(%v) = %q, want %q", err, got, want)
		}
	}
}
