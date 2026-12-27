package ledger

import (
	"errors"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidWorldAccount    = errors.New("world account is invalid")
	ErrInvalidTransferAccount = errors.New("only user accounts can deposit or withdraw")
)

func PostDeposit(transfer account.Transfer, world domain.Account, sequence int64, at time.Time) (Transaction, error) {
	lines, err := transferEntries(transfer, world, transfer.Amount.Units())
	if err != nil {
		return Transaction{}, err
	}
	return NewDepositTransaction(transfer.ExternalRef, sequence, at, lines)
}

func PostWithdrawal(transfer account.Transfer, world domain.Account, sequence int64, at time.Time) (Transaction, error) {
	lines, err := transferEntries(transfer, world, -transfer.Amount.Units())
	if err != nil {
		return Transaction{}, err
	}
	return NewWithdrawalTransaction(transfer.ExternalRef, sequence, at, lines)
}

func transferEntries(transfer account.Transfer, world domain.Account, delta int64) ([]Entry, error) {
	if !world.IsValid() || world.Type() != domain.AccountTypeWorld {
		return nil, ErrInvalidWorldAccount
	}
	if !transfer.Account.IsValid() || transfer.Account.Type() != domain.AccountTypeUser {
		return nil, ErrInvalidTransferAccount
	}
	asset := transfer.Amount.Asset()
	return []Entry{
		{transfer.Account.ID(), asset, EntryPrincipal, delta},
		{world.ID(), asset, EntryPrincipal, -delta},
	}, nil
}
