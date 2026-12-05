package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewAccountID(t *testing.T) {
	id, err := NewAccountID()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if version := id[6] >> 4; version != 4 {
		t.Errorf("expected UUID version 4, got %d", version)
	}
	if variant := id[8] >> 6; variant != 2 {
		t.Errorf("expected UUID variant 2, got %d", variant)
	}
}

func TestAccountIDString(t *testing.T) {
	id := AccountID{
		0x55, 0x0e, 0x84, 0x00,
		0xe2, 0x9b,
		0x41, 0xd4,
		0xa7, 0x16,
		0x44, 0x66, 0x55, 0x44, 0x00, 0x00,
	}
	expected := "550e8400-e29b-41d4-a716-446655440000"
	if got := id.String(); got != expected {
		t.Errorf("expected %q, got %q", expected, got)
	}
}

func TestNewAccount(t *testing.T) {
	account, err := NewAccount()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if account.ID() == (AccountID{}) {
		t.Error("expected a non-zero account ID")
	}
	if account.Status() != AccountStatusActive {
		t.Errorf("expected status %q, got %q", AccountStatusActive, account.Status())
	}
	if account.CreatedAt().IsZero() {
		t.Error("expected a non-zero creation timestamp")
	}
	if account.CreatedAt().Location() != time.UTC {
		t.Errorf("expected UTC timezone, got %v", account.CreatedAt().Location())
	}
}

func TestNewAccountGeneratesUniqueIDs(t *testing.T) {
	first, err := NewAccount()
	if err != nil {
		t.Fatalf("failed to create first account: %v", err)
	}
	second, err := NewAccount()
	if err != nil {
		t.Fatalf("failed to create second account: %v", err)
	}
	if first.ID() == second.ID() {
		t.Error("expected different IDs for different accounts")
	}
}

func TestAccountLifecycle(t *testing.T) {
	tests := []struct {
		name           string
		initialStatus  AccountStatus
		operation      func(*Account) error
		expectedStatus AccountStatus
		expectedError  error
	}{
		{
			name:           "suspend active account",
			initialStatus:  AccountStatusActive,
			operation:      (*Account).Suspend,
			expectedStatus: AccountStatusSuspended,
		},
		{
			name:           "reactivate suspended account",
			initialStatus:  AccountStatusSuspended,
			operation:      (*Account).Reactivate,
			expectedStatus: AccountStatusActive,
		},
		{
			name:           "close active account",
			initialStatus:  AccountStatusActive,
			operation:      (*Account).Close,
			expectedStatus: AccountStatusClosed,
		},
		{
			name:           "close suspended account",
			initialStatus:  AccountStatusSuspended,
			operation:      (*Account).Close,
			expectedStatus: AccountStatusClosed,
		},
		{
			name:           "suspend already suspended account",
			initialStatus:  AccountStatusSuspended,
			operation:      (*Account).Suspend,
			expectedStatus: AccountStatusSuspended,
			expectedError:  ErrAccountAlreadySuspended,
		},
		{
			name:           "reactivate already active account",
			initialStatus:  AccountStatusActive,
			operation:      (*Account).Reactivate,
			expectedStatus: AccountStatusActive,
			expectedError:  ErrAccountAlreadyActive,
		},
		{
			name:           "suspend closed account",
			initialStatus:  AccountStatusClosed,
			operation:      (*Account).Suspend,
			expectedStatus: AccountStatusClosed,
			expectedError:  ErrAccountClosed,
		},
		{
			name:           "reactivate closed account",
			initialStatus:  AccountStatusClosed,
			operation:      (*Account).Reactivate,
			expectedStatus: AccountStatusClosed,
			expectedError:  ErrAccountClosed,
		},
		{
			name:           "close already closed account",
			initialStatus:  AccountStatusClosed,
			operation:      (*Account).Close,
			expectedStatus: AccountStatusClosed,
			expectedError:  ErrAccountClosed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := Account{
				status: tt.initialStatus,
			}
			err := tt.operation(&account)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
			} else if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected error %v, got %v", tt.expectedError, err)
			}
			if account.Status() != tt.expectedStatus {
				t.Errorf("expected status %q, got %q", tt.expectedStatus, account.Status())
			}
		})
	}
}

func TestInvalidAccountStatus(t *testing.T) {
	account := Account{}
	err := account.Suspend()
	if err == nil {
		t.Fatal("expected an error for an invalid account status")
	}
	if account.Status() != "" {
		t.Errorf("expected status to remain empty, got %q", account.Status())
	}
}
