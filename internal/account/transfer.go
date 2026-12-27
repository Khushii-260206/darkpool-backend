package account

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

const MaxExternalRefLength = 128

var (
	ErrNilBalances         = errors.New("balances are nil")
	ErrInvalidExternalRef  = errors.New("external ref is empty, too long or has invalid characters")
	ErrExternalRefConflict = errors.New("external ref was already used for a different transfer")
	ErrInvalidAccount      = errors.New("account is invalid")
	ErrInvalidAmount       = errors.New("transfer amount must be greater than zero")
	ErrAccountSuspended    = errors.New("account is suspended")
)

type Transfer struct {
	ExternalRef string
	Account     domain.Account
	Amount      domain.Amount
}

type TransferResult struct {
	Balance   domain.Balance
	Duplicate bool
}

type transferKind uint8

const (
	transferDeposit transferKind = iota + 1
	transferWithdrawal
)

type balanceKey struct {
	accountID domain.AccountID
	assetCode string
}

type appliedTransfer struct {
	kind      transferKind
	accountID domain.AccountID
	amount    domain.Amount
}

type Balances struct {
	balances map[balanceKey]domain.Balance
	applied  map[string]appliedTransfer
}

func NewBalances() *Balances {
	return &Balances{
		balances: make(map[balanceKey]domain.Balance),
		applied:  make(map[string]appliedTransfer),
	}
}

func (b *Balances) Balance(id domain.AccountID, asset domain.Asset) (domain.Balance, bool) {
	if b == nil {
		return domain.Balance{}, false
	}
	balance, exists := b.balances[balanceKey{id, asset.Code()}]
	if !exists || balance.Asset() != asset {
		return domain.Balance{}, false
	}
	return balance, true
}

func (b *Balances) Hold(id domain.AccountID, amount domain.Amount) (domain.Balance, error) {
	if b == nil {
		return domain.Balance{}, ErrNilBalances
	}
	if !amount.IsValid() || amount.Units() == 0 {
		return domain.Balance{}, ErrInvalidAmount
	}
	key := balanceKey{id, amount.Asset().Code()}
	balance, exists := b.balances[key]
	if !exists {
		return domain.Balance{}, domain.ErrInsufficientAvailable
	}
	next, err := balance.Hold(amount)
	if err != nil {
		return balance, err
	}
	b.balances[key] = next
	return next, nil
}

func (b *Balances) Release(id domain.AccountID, amount domain.Amount) (domain.Balance, error) {
	if b == nil {
		return domain.Balance{}, ErrNilBalances
	}
	if !amount.IsValid() || amount.Units() == 0 {
		return domain.Balance{}, ErrInvalidAmount
	}
	key := balanceKey{id, amount.Asset().Code()}
	balance, exists := b.balances[key]
	if !exists {
		return domain.Balance{}, domain.ErrInsufficientHeld
	}
	next, err := balance.Release(amount)
	if err != nil {
		return balance, err
	}
	b.balances[key] = next
	return next, nil
}

func (b *Balances) Deposit(transfer Transfer) (TransferResult, error) {
	return b.apply(transferDeposit, transfer)
}

func (b *Balances) Withdraw(transfer Transfer) (TransferResult, error) {
	return b.apply(transferWithdrawal, transfer)
}

func (b *Balances) apply(kind transferKind, transfer Transfer) (TransferResult, error) {
	if b == nil {
		return TransferResult{}, ErrNilBalances
	}
	ref, err := normalizeExternalRef(transfer.ExternalRef)
	if err != nil {
		return TransferResult{}, err
	}
	if !transfer.Account.IsValid() {
		return TransferResult{}, ErrInvalidAccount
	}
	if !transfer.Amount.IsValid() || transfer.Amount.Units() == 0 {
		return TransferResult{}, ErrInvalidAmount
	}

	request := appliedTransfer{kind: kind, accountID: transfer.Account.ID(), amount: transfer.Amount}
	key := balanceKey{request.accountID, transfer.Amount.Asset().Code()}
	if previous, exists := b.applied[ref]; exists {
		if previous != request {
			return TransferResult{}, ErrExternalRefConflict
		}
		return TransferResult{Balance: b.balances[key], Duplicate: true}, nil
	}

	if err := checkStatus(kind, transfer.Account.Status()); err != nil {
		return TransferResult{}, err
	}
	balance, exists := b.balances[key]
	if !exists {
		balance, err = domain.NewBalance(transfer.Account, transfer.Amount.Asset())
		if err != nil {
			return TransferResult{}, fmt.Errorf("create balance: %w", err)
		}
	}
	if kind == transferDeposit {
		balance, err = balance.Credit(transfer.Amount)
	} else {
		balance, err = balance.Debit(transfer.Amount)
	}
	if err != nil {
		return TransferResult{}, err
	}

	b.balances[key] = balance
	b.applied[ref] = request
	return TransferResult{Balance: balance}, nil
}

func checkStatus(kind transferKind, status domain.AccountStatus) error {
	switch {
	case status == domain.AccountStatusClosed:
		return domain.ErrAccountClosed
	case status == domain.AccountStatusSuspended && kind == transferWithdrawal:
		return ErrAccountSuspended
	}
	return nil
}

func normalizeExternalRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" ||
		!utf8.ValidString(ref) ||
		strings.ContainsRune(ref, 0) ||
		utf8.RuneCountInString(ref) > MaxExternalRefLength {
		return "", ErrInvalidExternalRef
	}
	return ref, nil
}
