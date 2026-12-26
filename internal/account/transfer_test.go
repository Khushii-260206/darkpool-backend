package account

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func newAccount(t *testing.T, id domain.AccountID, accountType domain.AccountType) domain.Account {
	t.Helper()
	account, err := domain.NewAccountWithTypeAt(id, accountType, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return account
}

func newAsset(t *testing.T, code string, precision uint8) domain.Asset {
	t.Helper()
	asset, err := domain.NewAsset(code, code, precision)
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

func newAmount(t *testing.T, asset domain.Asset, units int64) domain.Amount {
	t.Helper()
	amount, err := domain.NewAmount(asset, units)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func assertAvailable(t *testing.T, balances *Balances, id domain.AccountID, asset domain.Asset, want int64) {
	t.Helper()
	balance, exists := balances.Balance(id, asset)
	if !exists || balance.Available().Units() != want || balance.Held().Units() != 0 {
		t.Fatalf("balance = %d/%d (exists %v), want %d/0",
			balance.Available().Units(), balance.Held().Units(), exists, want)
	}
}

func TestDepositAndWithdraw(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)

	result, err := balances.Deposit(Transfer{"dep-1", user, newAmount(t, usd, 100)})
	if err != nil || result.Duplicate || result.Balance.Available().Units() != 100 {
		t.Fatalf("Deposit() = %+v, %v", result, err)
	}
	result, err = balances.Withdraw(Transfer{"wd-1", user, newAmount(t, usd, 30)})
	if err != nil || result.Duplicate || result.Balance.Available().Units() != 70 {
		t.Fatalf("Withdraw() = %+v, %v", result, err)
	}
	assertAvailable(t, balances, user.ID(), usd, 70)
}

func TestDuplicateExternalRefIsNoOp(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	deposit := Transfer{"dep-1", user, newAmount(t, usd, 100)}
	withdrawal := Transfer{"wd-1", user, newAmount(t, usd, 100)}

	if _, err := balances.Deposit(deposit); err != nil {
		t.Fatal(err)
	}
	deposit.ExternalRef = "  dep-1 "
	result, err := balances.Deposit(deposit)
	if err != nil || !result.Duplicate || result.Balance.Available().Units() != 100 {
		t.Fatalf("repeat Deposit() = %+v, %v", result, err)
	}
	if _, err := balances.Withdraw(withdrawal); err != nil {
		t.Fatal(err)
	}
	result, err = balances.Withdraw(withdrawal)
	if err != nil || !result.Duplicate || result.Balance.Available().Units() != 0 {
		t.Fatalf("repeat Withdraw() = %+v, %v", result, err)
	}
	assertAvailable(t, balances, user.ID(), usd, 0)
}

func TestExternalRefConflict(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	other := newAccount(t, 2, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	original := Transfer{"ref-1", user, newAmount(t, usd, 100)}
	if _, err := balances.Deposit(original); err != nil {
		t.Fatal(err)
	}

	tests := map[string]func() (TransferResult, error){
		"other kind":    func() (TransferResult, error) { return balances.Withdraw(original) },
		"other account": func() (TransferResult, error) { return balances.Deposit(Transfer{"ref-1", other, original.Amount}) },
		"other amount": func() (TransferResult, error) {
			return balances.Deposit(Transfer{"ref-1", user, newAmount(t, usd, 101)})
		},
		"other asset": func() (TransferResult, error) {
			return balances.Deposit(Transfer{"ref-1", user, newAmount(t, newAsset(t, "BTC", 8), 100)})
		},
	}
	for name, run := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := run(); !errors.Is(err, ErrExternalRefConflict) {
				t.Errorf("error = %v", err)
			}
		})
	}
	assertAvailable(t, balances, user.ID(), usd, 100)
	if _, exists := balances.Balance(other.ID(), usd); exists {
		t.Error("conflicting transfer created a balance")
	}
}

func TestFailedTransferDoesNotUseExternalRef(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	withdrawal := Transfer{"wd-1", user, newAmount(t, usd, 50)}

	if _, err := balances.Withdraw(withdrawal); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("Withdraw() error = %v", err)
	}
	if _, exists := balances.Balance(user.ID(), usd); exists {
		t.Fatal("failed withdrawal created a balance")
	}
	if _, err := balances.Deposit(Transfer{"dep-1", user, newAmount(t, usd, 50)}); err != nil {
		t.Fatal(err)
	}
	result, err := balances.Withdraw(withdrawal)
	if err != nil || result.Duplicate {
		t.Fatalf("retried Withdraw() = %+v, %v", result, err)
	}
	assertAvailable(t, balances, user.ID(), usd, 0)
}

func TestTransferAccountStatus(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	first := Transfer{"dep-1", user, newAmount(t, usd, 100)}
	if _, err := balances.Deposit(first); err != nil {
		t.Fatal(err)
	}

	suspended := user
	if err := suspended.Suspend(); err != nil {
		t.Fatal(err)
	}
	if _, err := balances.Withdraw(Transfer{"wd-1", suspended, first.Amount}); !errors.Is(err, ErrAccountSuspended) {
		t.Errorf("suspended Withdraw() error = %v", err)
	}
	if _, err := balances.Deposit(Transfer{"dep-2", suspended, first.Amount}); err != nil {
		t.Errorf("suspended Deposit() error = %v", err)
	}

	closed := user
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := balances.Deposit(Transfer{"dep-3", closed, first.Amount}); !errors.Is(err, domain.ErrAccountClosed) {
		t.Errorf("closed Deposit() error = %v", err)
	}
	if _, err := balances.Withdraw(Transfer{"wd-2", closed, first.Amount}); !errors.Is(err, domain.ErrAccountClosed) {
		t.Errorf("closed Withdraw() error = %v", err)
	}
	first.Account = closed
	if result, err := balances.Deposit(first); err != nil || !result.Duplicate {
		t.Errorf("repeat after close = %+v, %v", result, err)
	}
	assertAvailable(t, balances, user.ID(), usd, 200)
}

func TestTransferRejectsBadInput(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	amount := newAmount(t, usd, 1)

	tests := []struct {
		name     string
		transfer Transfer
		err      error
	}{
		{"empty ref", Transfer{" ", user, amount}, ErrInvalidExternalRef},
		{"long ref", Transfer{strings.Repeat("a", MaxExternalRefLength+1), user, amount}, ErrInvalidExternalRef},
		{"NUL in ref", Transfer{"a\x00b", user, amount}, ErrInvalidExternalRef},
		{"invalid UTF-8", Transfer{"\xff", user, amount}, ErrInvalidExternalRef},
		{"no account", Transfer{"r", domain.Account{}, amount}, ErrInvalidAccount},
		{"no amount", Transfer{"r", user, domain.Amount{}}, ErrInvalidAmount},
		{"zero amount", Transfer{"r", user, newAmount(t, usd, 0)}, ErrInvalidAmount},
		{"fee account", Transfer{"r", newAccount(t, 2, domain.AccountTypeFee), amount}, domain.ErrBalanceAccountType},
		{"world account", Transfer{"r", newAccount(t, 3, domain.AccountTypeWorld), amount}, domain.ErrBalanceAccountType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := balances.Deposit(tt.transfer); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}

	var missing *Balances
	if _, err := missing.Deposit(Transfer{"r", user, amount}); !errors.Is(err, ErrNilBalances) {
		t.Errorf("nil Deposit() error = %v", err)
	}
	if _, exists := missing.Balance(user.ID(), usd); exists {
		t.Error("nil Balance() found a balance")
	}
}

func TestDepositOverflowAndAssetMismatchChangeNothing(t *testing.T) {
	balances := NewBalances()
	user := newAccount(t, 1, domain.AccountTypeUser)
	usd := newAsset(t, "USD", 2)
	if _, err := balances.Deposit(Transfer{"dep-1", user, newAmount(t, usd, math.MaxInt64)}); err != nil {
		t.Fatal(err)
	}

	if _, err := balances.Deposit(Transfer{"dep-2", user, newAmount(t, usd, 1)}); !errors.Is(err, domain.ErrBalanceOverflow) {
		t.Errorf("overflow error = %v", err)
	}
	wrong := newAsset(t, "USD", 6)
	if _, err := balances.Withdraw(Transfer{"wd-1", user, newAmount(t, wrong, 1)}); !errors.Is(err, domain.ErrAmountAssetMismatch) {
		t.Errorf("mismatch error = %v", err)
	}
	if _, exists := balances.Balance(user.ID(), wrong); exists {
		t.Error("Balance() matched a different asset")
	}
	assertAvailable(t, balances, user.ID(), usd, math.MaxInt64)
}
