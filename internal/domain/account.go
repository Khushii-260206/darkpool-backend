package domain

import (
	"errors"
	"fmt"
	"time"
)

type AccountID int64

func (id AccountID) IsValid() bool {
	return id > 0
}

func (id AccountID) String() string {
	return fmt.Sprintf("%d", id)
}

type AccountType string

const (
	AccountTypeUser  AccountType = "user"
	AccountTypeFee   AccountType = "fee"
	AccountTypeWorld AccountType = "world"
)

func (t AccountType) IsValid() bool {
	switch t {
	case AccountTypeUser, AccountTypeFee, AccountTypeWorld:
		return true
	default:
		return false
	}
}

type AccountStatus string

const (
	AccountStatusActive    AccountStatus = "ACTIVE"
	AccountStatusSuspended AccountStatus = "SUSPENDED"
	AccountStatusClosed    AccountStatus = "CLOSED"
)

func (s AccountStatus) IsValid() bool {
	switch s {
	case AccountStatusActive, AccountStatusSuspended, AccountStatusClosed:
		return true
	default:
		return false
	}
}

var (
	ErrInvalidAccountID        = errors.New("account ID must be positive")
	ErrInvalidAccountType      = errors.New("account type is invalid")
	ErrInvalidAccountStatus    = errors.New("account status is invalid")
	ErrInvalidAccountTimestamp = errors.New("account creation timestamp is invalid")
	ErrAccountAlreadySuspended = errors.New("account is already suspended")
	ErrAccountAlreadyActive    = errors.New("account is already active")
	ErrAccountClosed           = errors.New("account is closed")
)

type Account struct {
	id          AccountID
	accountType AccountType
	status      AccountStatus
	createdAt   time.Time
}

func NewAccount(id AccountID) (Account, error) {
	return NewAccountAt(id, time.Now().UTC())
}

func NewAccountAt(id AccountID, createdAt time.Time) (Account, error) {
	return NewAccountWithTypeAt(
		id,
		AccountTypeUser,
		createdAt,
	)
}

func NewAccountWithType(
	id AccountID,
	accountType AccountType,
) (Account, error) {
	return NewAccountWithTypeAt(
		id,
		accountType,
		time.Now().UTC(),
	)
}

func NewAccountWithTypeAt(
	id AccountID,
	accountType AccountType,
	createdAt time.Time,
) (Account, error) {
	if !id.IsValid() {
		return Account{}, ErrInvalidAccountID
	}
	if !accountType.IsValid() {
		return Account{}, ErrInvalidAccountType
	}
	if createdAt.IsZero() {
		return Account{}, ErrInvalidAccountTimestamp
	}
	return Account{
		id:          id,
		accountType: accountType,
		status:      AccountStatusActive,
		createdAt:   createdAt.UTC(),
	}, nil
}

func (a Account) IsValid() bool {
	return a.id.IsValid() &&
		a.accountType.IsValid() &&
		a.status.IsValid() &&
		!a.createdAt.IsZero()
}

func (a Account) ID() AccountID {
	return a.id
}

func (a Account) Type() AccountType {
	return a.accountType
}

func (a Account) Status() AccountStatus {
	return a.status
}

func (a Account) CreatedAt() time.Time {
	return a.createdAt
}

func (a *Account) Suspend() error {
	if a == nil {
		return ErrInvalidAccountStatus
	}
	switch a.status {
	case AccountStatusActive:
		a.status = AccountStatusSuspended
		return nil
	case AccountStatusSuspended:
		return ErrAccountAlreadySuspended
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("%w: %q", ErrInvalidAccountStatus, a.status)
	}
}

func (a *Account) Reactivate() error {
	if a == nil {
		return ErrInvalidAccountStatus
	}
	switch a.status {
	case AccountStatusSuspended:
		a.status = AccountStatusActive
		return nil
	case AccountStatusActive:
		return ErrAccountAlreadyActive
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("%w: %q", ErrInvalidAccountStatus, a.status)
	}
}

func (a *Account) Close() error {
	if a == nil {
		return ErrInvalidAccountStatus
	}
	switch a.status {
	case AccountStatusActive, AccountStatusSuspended:
		a.status = AccountStatusClosed
		return nil
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("%w: %q", ErrInvalidAccountStatus, a.status)
	}
}
