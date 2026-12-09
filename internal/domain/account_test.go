package domain

import (
	"errors"
	"testing"
	"time"
)

var testAccountTime = time.Date(
	2026, time.December, 9,
	10, 30, 0, 0,
	time.UTC,
)

func newTestAccount(t *testing.T, status AccountStatus) Account {
	t.Helper()
	account, err := NewAccountAt(
		AccountID(42),
		testAccountTime,
	)
	if err != nil {
		t.Fatalf("failed to create account: %v", err)
	}
	account.status = status
	return account
}

func TestAccountIDIsValid(t *testing.T) {
	tests := []struct {
		name  string
		id    AccountID
		valid bool
	}{
		{"positive ID", 1, true},
		{"large positive ID", 9223372036854775807, true},
		{"zero ID", 0, false},
		{"negative ID", -1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.id.IsValid(); got != tt.valid {
				t.Errorf("IsValid() = %v, want %v", got, tt.valid)
			}
		})
	}
}

func TestAccountIDString(t *testing.T) {
	id := AccountID(12345)
	if got := id.String(); got != "12345" {
		t.Errorf("String() = %q, want %q", got, "12345")
	}
}

func TestAccountTypeIsValid(t *testing.T) {
	tests := []struct {
		name        string
		accountType AccountType
		want        bool
	}{
		{"user", AccountTypeUser, true},
		{"fee", AccountTypeFee, true},
		{"world", AccountTypeWorld, true},
		{"empty", "", false},
		{"unknown", "unknown", false},
		{"uppercase user", "USER", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.accountType.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAccountStatusIsValid(t *testing.T) {
	tests := []struct {
		name   string
		status AccountStatus
		want   bool
	}{
		{"active", AccountStatusActive, true},
		{"suspended", AccountStatusSuspended, true},
		{"closed", AccountStatusClosed, true},
		{"empty", "", false},
		{"unknown", "UNKNOWN", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewAccount(t *testing.T) {
	account, err := NewAccount(AccountID(42))
	if err != nil {
		t.Fatalf("NewAccount() error = %v", err)
	}
	if account.ID() != 42 {
		t.Errorf("ID() = %d, want 42", account.ID())
	}
	if account.Type() != AccountTypeUser {
		t.Errorf("Type() = %q, want %q", account.Type(), AccountTypeUser)
	}
	if account.Status() != AccountStatusActive {
		t.Errorf("Status() = %q, want %q", account.Status(), AccountStatusActive)
	}
	if account.CreatedAt().IsZero() {
		t.Error("CreatedAt() should not be zero")
	}
	if account.CreatedAt().Location() != time.UTC {
		t.Errorf("CreatedAt() location = %v, want UTC", account.CreatedAt().Location())
	}
	if !account.IsValid() {
		t.Error("expected newly created account to be valid")
	}
}

func TestNewAccountAt(t *testing.T) {
	originalTime := time.Date(
		2026, time.December, 9,
		10, 30, 0, 0,
		time.FixedZone("IST", 5*60*60+30*60),
	)
	account, err := NewAccountAt(AccountID(42), originalTime)
	if err != nil {
		t.Fatalf("NewAccountAt() error = %v", err)
	}
	if account.ID() != 42 {
		t.Errorf("ID() = %d, want 42", account.ID())
	}
	if account.Type() != AccountTypeUser {
		t.Errorf("Type() = %q, want %q", account.Type(), AccountTypeUser)
	}
	if account.Status() != AccountStatusActive {
		t.Errorf("Status() = %q, want %q", account.Status(), AccountStatusActive)
	}
	if account.CreatedAt().Location() != time.UTC {
		t.Errorf("CreatedAt() location = %v, want UTC", account.CreatedAt().Location())
	}
	if !account.CreatedAt().Equal(originalTime) {
		t.Errorf("CreatedAt() = %v, want %v", account.CreatedAt(), originalTime)
	}
}

func TestNewAccountWithType(t *testing.T) {
	tests := []struct {
		name        string
		accountType AccountType
	}{
		{"user account", AccountTypeUser},
		{"fee account", AccountTypeFee},
		{"world account", AccountTypeWorld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account, err := NewAccountWithType(42, tt.accountType)
			if err != nil {
				t.Fatalf("NewAccountWithType() error = %v", err)
			}
			if account.Type() != tt.accountType {
				t.Errorf("Type() = %q, want %q", account.Type(), tt.accountType)
			}
			if account.Status() != AccountStatusActive {
				t.Errorf("Status() = %q, want %q", account.Status(), AccountStatusActive)
			}
			if !account.IsValid() {
				t.Error("expected account to be valid")
			}
		})
	}
}

func TestNewAccountWithTypeAt(t *testing.T) {
	tests := []struct {
		name        string
		accountType AccountType
	}{
		{"user", AccountTypeUser},
		{"fee", AccountTypeFee},
		{"world", AccountTypeWorld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account, err := NewAccountWithTypeAt(
				42,
				tt.accountType,
				testAccountTime,
			)
			if err != nil {
				t.Fatalf("NewAccountWithTypeAt() error = %v", err)
			}
			if account.Type() != tt.accountType {
				t.Errorf("Type() = %q, want %q", account.Type(), tt.accountType)
			}
			if !account.CreatedAt().Equal(testAccountTime) {
				t.Errorf("CreatedAt() = %v, want %v", account.CreatedAt(), testAccountTime)
			}
		})
	}
}

func TestNewAccountWithTypeAtRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name          string
		id            AccountID
		accountType   AccountType
		createdAt     time.Time
		expectedError error
	}{
		{
			name:          "zero account ID",
			id:            0,
			accountType:   AccountTypeUser,
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountID,
		},
		{
			name:          "negative account ID",
			id:            -1,
			accountType:   AccountTypeUser,
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountID,
		},
		{
			name:          "invalid account type",
			id:            42,
			accountType:   "unknown",
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountType,
		},
		{
			name:          "empty account type",
			id:            42,
			accountType:   "",
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountType,
		},
		{
			name:          "zero timestamp",
			id:            42,
			accountType:   AccountTypeUser,
			createdAt:     time.Time{},
			expectedError: ErrInvalidAccountTimestamp,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAccountWithTypeAt(
				tt.id,
				tt.accountType,
				tt.createdAt,
			)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error = %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func TestNewAccountAtRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name          string
		id            AccountID
		createdAt     time.Time
		expectedError error
	}{
		{
			name:          "zero account ID",
			id:            0,
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountID,
		},
		{
			name:          "negative account ID",
			id:            -1,
			createdAt:     testAccountTime,
			expectedError: ErrInvalidAccountID,
		},
		{
			name:          "zero timestamp",
			id:            42,
			createdAt:     time.Time{},
			expectedError: ErrInvalidAccountTimestamp,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAccountAt(tt.id, tt.createdAt)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error = %v, want %v", err, tt.expectedError)
			}
		})
	}
}

func TestNewAccountRejectsInvalidID(t *testing.T) {
	tests := []AccountID{0, -1}
	for _, id := range tests {
		_, err := NewAccount(id)
		if !errors.Is(err, ErrInvalidAccountID) {
			t.Errorf("NewAccount(%d) error = %v, want %v", id, err, ErrInvalidAccountID)
		}
	}
}

func TestAccountIsValid(t *testing.T) {
	validAccount := newTestAccount(t, AccountStatusActive)
	tests := []struct {
		name    string
		account Account
		want    bool
	}{
		{
			name:    "valid account",
			account: validAccount,
			want:    true,
		},
		{
			name:    "zero value account",
			account: Account{},
			want:    false,
		},
		{
			name: "invalid ID",
			account: Account{
				id:          0,
				accountType: AccountTypeUser,
				status:      AccountStatusActive,
				createdAt:   validAccount.CreatedAt(),
			},
			want: false,
		},
		{
			name: "invalid account type",
			account: Account{
				id:          42,
				accountType: "unknown",
				status:      AccountStatusActive,
				createdAt:   validAccount.CreatedAt(),
			},
			want: false,
		},
		{
			name: "missing account type",
			account: Account{
				id:        42,
				status:    AccountStatusActive,
				createdAt: validAccount.CreatedAt(),
			},
			want: false,
		},
		{
			name: "invalid status",
			account: Account{
				id:          42,
				accountType: AccountTypeUser,
				status:      "UNKNOWN",
				createdAt:   validAccount.CreatedAt(),
			},
			want: false,
		},
		{
			name: "zero timestamp",
			account: Account{
				id:          42,
				accountType: AccountTypeUser,
				status:      AccountStatusActive,
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.account.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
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
			account := newTestAccount(t, tt.initialStatus)
			err := tt.operation(&account)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error = %v, want %v", err, tt.expectedError)
			}
			if account.Status() != tt.expectedStatus {
				t.Errorf("Status() = %q, want %q", account.Status(), tt.expectedStatus)
			}
		})
	}
}

func TestInvalidAccountStatus(t *testing.T) {
	account := newTestAccount(t, AccountStatusActive)
	account.status = ""
	err := account.Suspend()
	if !errors.Is(err, ErrInvalidAccountStatus) {
		t.Fatalf("expected %v, got %v", ErrInvalidAccountStatus, err)
	}
	if account.Status() != "" {
		t.Errorf("status = %q, want empty status", account.Status())
	}
}

func TestAccountLifecycleWithNilReceiver(t *testing.T) {
	var account *Account
	tests := []struct {
		name      string
		operation func(*Account) error
	}{
		{"suspend", (*Account).Suspend},
		{"reactivate", (*Account).Reactivate},
		{"close", (*Account).Close},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.operation(account)
			if !errors.Is(err, ErrInvalidAccountStatus) {
				t.Errorf("expected %v, got %v", ErrInvalidAccountStatus, err)
			}
		})
	}
}
