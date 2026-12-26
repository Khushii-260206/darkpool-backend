package domain

import (
	"errors"
	"fmt"
	"math"
)

var (
	ErrInvalidBalance        = errors.New("balance is invalid")
	ErrBalanceAccountType    = errors.New("only user accounts can hold balances")
	ErrBalanceOverflow       = errors.New("balance total exceeds the supported integer range")
	ErrInsufficientAvailable = fmt.Errorf("%w: available balance", ErrInsufficientAmount)
	ErrInsufficientHeld      = fmt.Errorf("%w: held balance", ErrInsufficientAmount)
)

type Balance struct {
	accountID AccountID
	available Amount
	held      Amount
}

func NewBalance(account Account, asset Asset) (Balance, error) {
	if !account.IsValid() {
		return Balance{}, ErrInvalidBalance
	}
	if account.Type() != AccountTypeUser {
		return Balance{}, ErrBalanceAccountType
	}
	zero, err := NewAmount(asset, 0)
	if err != nil {
		return Balance{}, err
	}
	return Balance{accountID: account.ID(), available: zero, held: zero}, nil
}

func (b Balance) IsValid() bool {
	return b.accountID.IsValid() &&
		b.available.IsValid() &&
		b.held.IsValid() &&
		b.available.Asset() == b.held.Asset() &&
		b.available.Units() <= math.MaxInt64-b.held.Units()
}

func (b Balance) AccountID() AccountID {
	return b.accountID
}

func (b Balance) Asset() Asset {
	return b.available.Asset()
}

func (b Balance) Available() Amount {
	return b.available
}

func (b Balance) Held() Amount {
	return b.held
}

func (b Balance) Credit(amount Amount) (Balance, error) {
	if err := b.check(amount); err != nil {
		return b, err
	}
	if amount.Units() > math.MaxInt64-b.available.Units()-b.held.Units() {
		return b, ErrBalanceOverflow
	}
	available, err := b.available.Add(amount)
	if err != nil {
		return b, err
	}
	b.available = available
	return b, nil
}

func (b Balance) Debit(amount Amount) (Balance, error) {
	if err := b.check(amount); err != nil {
		return b, err
	}
	available, err := take(b.available, amount, ErrInsufficientAvailable)
	if err != nil {
		return b, err
	}
	b.available = available
	return b, nil
}

func (b Balance) Hold(amount Amount) (Balance, error) {
	if err := b.check(amount); err != nil {
		return b, err
	}
	available, err := take(b.available, amount, ErrInsufficientAvailable)
	if err != nil {
		return b, err
	}
	held, err := b.held.Add(amount)
	if err != nil {
		return b, err
	}
	b.available, b.held = available, held
	return b, nil
}

func (b Balance) Release(amount Amount) (Balance, error) {
	if err := b.check(amount); err != nil {
		return b, err
	}
	held, err := take(b.held, amount, ErrInsufficientHeld)
	if err != nil {
		return b, err
	}
	available, err := b.available.Add(amount)
	if err != nil {
		return b, err
	}
	b.available, b.held = available, held
	return b, nil
}

func (b Balance) DebitHeld(amount Amount) (Balance, error) {
	if err := b.check(amount); err != nil {
		return b, err
	}
	held, err := take(b.held, amount, ErrInsufficientHeld)
	if err != nil {
		return b, err
	}
	b.held = held
	return b, nil
}

func (b Balance) check(amount Amount) error {
	if !b.IsValid() {
		return ErrInvalidBalance
	}
	if !amount.IsValid() {
		return ErrInvalidAmountAsset
	}
	if amount.Asset() != b.Asset() {
		return ErrAmountAssetMismatch
	}
	return nil
}

func take(from, amount Amount, insufficient error) (Amount, error) {
	if from.Units() < amount.Units() {
		return Amount{}, insufficient
	}
	return from.Subtract(amount)
}
