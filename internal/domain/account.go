package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type AccountID [16]byte

func NewAccountID() (AccountID, error) {
	var id AccountID
	_, err := rand.Read(id[:])
	if err != nil {
		return AccountID{}, fmt.Errorf("generate account ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id, nil
}

func (id AccountID) String() string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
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
	ErrAccountAlreadySuspended = errors.New("account is already suspended")
	ErrAccountAlreadyActive    = errors.New("account is already active")
	ErrAccountClosed           = errors.New("account is closed")
)

type Account struct {
	id        AccountID
	status    AccountStatus
	createdAt time.Time
}

func NewAccount() (Account, error) {
	id, err := NewAccountID()
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	return Account{
		id:        id,
		status:    AccountStatusActive,
		createdAt: time.Now().UTC(),
	}, nil
}

func (a Account) ID() AccountID {
	return a.id
}

func (a Account) Status() AccountStatus {
	return a.status
}

func (a Account) CreatedAt() time.Time {
	return a.createdAt
}

func (a *Account) Suspend() error {
	switch a.status {
	case AccountStatusActive:
		a.status = AccountStatusSuspended
		return nil
	case AccountStatusSuspended:
		return ErrAccountAlreadySuspended
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("invalid account status: %q", a.status)
	}
}

func (a *Account) Reactivate() error {
	switch a.status {
	case AccountStatusSuspended:
		a.status = AccountStatusActive
		return nil
	case AccountStatusActive:
		return ErrAccountAlreadyActive
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("invalid account status: %q", a.status)
	}
}

func (a *Account) Close() error {
	switch a.status {
	case AccountStatusActive, AccountStatusSuspended:
		a.status = AccountStatusClosed
		return nil
	case AccountStatusClosed:
		return ErrAccountClosed
	default:
		return fmt.Errorf("invalid account status: %q", a.status)
	}
}
