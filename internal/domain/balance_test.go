package domain

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
)

func newBalanceAsset(t *testing.T, code string) Asset {
	t.Helper()
	asset, err := NewAsset(code, code, 2)
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

func newBalanceAmount(t *testing.T, asset Asset, units int64) Amount {
	t.Helper()
	amount, err := NewAmount(asset, units)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func newFundedBalance(t *testing.T, available, held int64) Balance {
	t.Helper()
	asset := newBalanceAsset(t, "USD")
	balance, err := NewBalance(newTestAccount(t, AccountStatusActive), asset)
	if err != nil {
		t.Fatal(err)
	}
	balance, err = balance.Credit(newBalanceAmount(t, asset, available))
	if err != nil {
		t.Fatal(err)
	}
	balance, err = balance.Credit(newBalanceAmount(t, asset, held))
	if err != nil {
		t.Fatal(err)
	}
	balance, err = balance.Hold(newBalanceAmount(t, asset, held))
	if err != nil {
		t.Fatal(err)
	}
	return balance
}

func TestNewBalance(t *testing.T) {
	asset := newBalanceAsset(t, "USD")
	account := newTestAccount(t, AccountStatusActive)

	balance, err := NewBalance(account, asset)
	if err != nil {
		t.Fatal(err)
	}
	if !balance.IsValid() || balance.AccountID() != account.ID() || balance.Asset() != asset ||
		balance.Available().Units() != 0 || balance.Held().Units() != 0 {
		t.Fatalf("NewBalance() = %+v", balance)
	}

	if _, err := NewBalance(Account{}, asset); !errors.Is(err, ErrInvalidBalance) {
		t.Errorf("zero account error = %v", err)
	}
	if _, err := NewBalance(account, Asset{}); !errors.Is(err, ErrInvalidAmountAsset) {
		t.Errorf("zero asset error = %v", err)
	}
	for _, accountType := range []AccountType{AccountTypeFee, AccountTypeWorld} {
		system, err := NewAccountWithTypeAt(AccountID(1), accountType, testAccountTime)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewBalance(system, asset); !errors.Is(err, ErrBalanceAccountType) {
			t.Errorf("%s account error = %v", accountType, err)
		}
	}
}

func TestBalanceOperations(t *testing.T) {
	tests := []struct {
		name      string
		apply     func(Balance, Amount) (Balance, error)
		units     int64
		available int64
		held      int64
		err       error
	}{
		{"credit", Balance.Credit, 25, 125, 40, nil},
		{"debit", Balance.Debit, 100, 0, 40, nil},
		{"debit more than available", Balance.Debit, 101, 100, 40, ErrInsufficientAvailable},
		{"hold", Balance.Hold, 100, 0, 140, nil},
		{"hold more than available", Balance.Hold, 101, 100, 40, ErrInsufficientAvailable},
		{"release", Balance.Release, 40, 140, 0, nil},
		{"release more than held", Balance.Release, 41, 100, 40, ErrInsufficientHeld},
		{"debit held", Balance.DebitHeld, 40, 100, 0, nil},
		{"debit more than held", Balance.DebitHeld, 41, 100, 40, ErrInsufficientHeld},
		{"zero", Balance.Hold, 0, 100, 40, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := newFundedBalance(t, 100, 40)
			after, err := tt.apply(before, newBalanceAmount(t, before.Asset(), tt.units))
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			if after.Available().Units() != tt.available || after.Held().Units() != tt.held {
				t.Errorf("balance = %d/%d, want %d/%d",
					after.Available().Units(), after.Held().Units(), tt.available, tt.held)
			}
			if before.Available().Units() != 100 || before.Held().Units() != 40 {
				t.Errorf("original balance changed: %+v", before)
			}
		})
	}
}

func TestBalanceRejectsBadInput(t *testing.T) {
	balance := newFundedBalance(t, 100, 40)
	operations := map[string]func(Balance, Amount) (Balance, error){
		"credit":     Balance.Credit,
		"debit":      Balance.Debit,
		"hold":       Balance.Hold,
		"release":    Balance.Release,
		"debit held": Balance.DebitHeld,
	}
	other := newBalanceAmount(t, newBalanceAsset(t, "BTC"), 1)
	valid := newBalanceAmount(t, balance.Asset(), 1)
	for name, apply := range operations {
		t.Run(name, func(t *testing.T) {
			if after, err := apply(balance, other); !errors.Is(err, ErrAmountAssetMismatch) || after != balance {
				t.Errorf("other asset = %+v, %v", after, err)
			}
			if after, err := apply(balance, Amount{}); !errors.Is(err, ErrInvalidAmountAsset) || after != balance {
				t.Errorf("zero amount value = %+v, %v", after, err)
			}
			if _, err := apply(Balance{}, valid); !errors.Is(err, ErrInvalidBalance) {
				t.Errorf("zero balance error = %v", err)
			}
		})
	}
}

func TestBalanceTotalCannotOverflow(t *testing.T) {
	balance := newFundedBalance(t, 0, math.MaxInt64)
	after, err := balance.Credit(newBalanceAmount(t, balance.Asset(), 1))
	if !errors.Is(err, ErrBalanceOverflow) || after != balance {
		t.Fatalf("Credit() = %+v, %v", after, err)
	}
	released, err := balance.Release(newBalanceAmount(t, balance.Asset(), math.MaxInt64))
	if err != nil || released.Available().Units() != math.MaxInt64 {
		t.Fatalf("Release() = %+v, %v", released, err)
	}
}

func TestBalanceMatchesModelOverRandomOperations(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	balance := newFundedBalance(t, 0, 0)
	var available, held int64
	for step := range 10_000 {
		units := random.Int64N(1_000)
		amount := newBalanceAmount(t, balance.Asset(), units)
		var next Balance
		var err error
		allowed := true
		switch random.IntN(5) {
		case 0:
			next, err = balance.Credit(amount)
			available += units
		case 1:
			next, err = balance.Debit(amount)
			if allowed = units <= available; allowed {
				available -= units
			}
		case 2:
			next, err = balance.Hold(amount)
			if allowed = units <= available; allowed {
				available, held = available-units, held+units
			}
		case 3:
			next, err = balance.Release(amount)
			if allowed = units <= held; allowed {
				available, held = available+units, held-units
			}
		case 4:
			next, err = balance.DebitHeld(amount)
			if allowed = units <= held; allowed {
				held -= units
			}
		}
		if allowed != (err == nil) {
			t.Fatalf("step %d: allowed = %v, error = %v", step, allowed, err)
		}
		balance = next
		if !balance.IsValid() || balance.Available().Units() != available || balance.Held().Units() != held {
			t.Fatalf("step %d: balance = %d/%d, want %d/%d",
				step, balance.Available().Units(), balance.Held().Units(), available, held)
		}
	}
}
