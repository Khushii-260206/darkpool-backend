package account

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestRelease(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	if _, err := balances.Release(user.ID(), newAmount(t, usd, 1)); !errors.Is(err, domain.ErrInsufficientHeld) {
		t.Fatalf("Release() without balance error = %v", err)
	}
	if _, err := balances.Deposit(Transfer{"dep-1", user, newAmount(t, usd, 100)}); err != nil {
		t.Fatal(err)
	}
	if _, err := balances.Hold(user.ID(), newAmount(t, usd, 60)); err != nil {
		t.Fatal(err)
	}

	balance, err := balances.Release(user.ID(), newAmount(t, usd, 25))
	if err != nil || balance.Available().Units() != 65 || balance.Held().Units() != 35 {
		t.Fatalf("Release() = %+v, %v", balance, err)
	}
	if _, err := balances.Release(user.ID(), newAmount(t, usd, 36)); !errors.Is(err, domain.ErrInsufficientHeld) {
		t.Errorf("over release error = %v", err)
	}
	if _, err := balances.Release(user.ID(), newAmount(t, usd, 0)); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("zero error = %v", err)
	}
	var missing *Balances
	if _, err := missing.Release(user.ID(), newAmount(t, usd, 1)); !errors.Is(err, ErrNilBalances) {
		t.Errorf("nil error = %v", err)
	}
	after, _ := balances.Balance(user.ID(), usd)
	if after != balance {
		t.Errorf("failed releases changed the balance: %+v", after)
	}
}
