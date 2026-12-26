package account

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestHold(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	if _, err := balances.Hold(user.ID(), newAmount(t, usd, 1)); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("Hold() without balance error = %v", err)
	}
	if _, err := balances.Deposit(Transfer{"dep-1", user, newAmount(t, usd, 100)}); err != nil {
		t.Fatal(err)
	}

	balance, err := balances.Hold(user.ID(), newAmount(t, usd, 60))
	if err != nil || balance.Available().Units() != 40 || balance.Held().Units() != 60 {
		t.Fatalf("Hold() = %+v, %v", balance, err)
	}
	if _, err := balances.Hold(user.ID(), newAmount(t, usd, 41)); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Errorf("overdraft error = %v", err)
	}
	if _, err := balances.Hold(user.ID(), newAmount(t, usd, 0)); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("zero error = %v", err)
	}
	if _, err := balances.Hold(user.ID(), newAmount(t, newAsset(t, "USD", 6), 1)); !errors.Is(err, domain.ErrAmountAssetMismatch) {
		t.Errorf("mismatch error = %v", err)
	}
	var missing *Balances
	if _, err := missing.Hold(user.ID(), newAmount(t, usd, 1)); !errors.Is(err, ErrNilBalances) {
		t.Errorf("nil error = %v", err)
	}
	after, _ := balances.Balance(user.ID(), usd)
	if after != balance {
		t.Errorf("failed holds changed the balance: %+v", after)
	}
}
