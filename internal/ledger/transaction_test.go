package ledger

import (
	"errors"
	"math"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var testTime = time.Date(2026, 12, 28, 10, 0, 0, 0, time.FixedZone("IST", 19_800))

func newAsset(t *testing.T, code string) domain.Asset {
	t.Helper()
	asset, err := domain.NewAsset(code, code, 2)
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

func newEntry(t *testing.T, id domain.AccountID, asset domain.Asset, entryType EntryType, delta int64) Entry {
	t.Helper()
	entry, err := NewEntry(id, asset, entryType, delta)
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestNewEntryRejectsBadInput(t *testing.T) {
	usd := newAsset(t, "USD")
	tests := []struct {
		name      string
		id        domain.AccountID
		asset     domain.Asset
		entryType EntryType
		delta     int64
		err       error
	}{
		{"account", 0, usd, EntryPrincipal, 1, ErrInvalidEntryAccount},
		{"asset", 1, domain.Asset{}, EntryPrincipal, 1, ErrInvalidEntryAsset},
		{"type", 1, usd, 0, 1, ErrInvalidEntryType},
		{"zero delta", 1, usd, EntryFee, 0, ErrInvalidEntryDelta},
		{"unnegatable delta", 1, usd, EntryFee, math.MinInt64, ErrInvalidEntryDelta},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewEntry(tt.id, tt.asset, tt.entryType, tt.delta); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestTransactionIsImmutable(t *testing.T) {
	usd := newAsset(t, "USD")
	entries := []Entry{
		newEntry(t, 1, usd, EntryPrincipal, -100),
		newEntry(t, 1, usd, EntryFee, -1),
		newEntry(t, 2, usd, EntryPrincipal, 101),
	}
	original := entries[0]
	transaction, err := NewTradeTransaction(7, 3, testTime, entries)
	if err != nil {
		t.Fatal(err)
	}

	entries[0] = entries[2]
	transaction.Entries()[0] = entries[2]
	got := transaction.Entries()
	if len(got) != 3 || got[0] != original || got[0].Delta() != -100 || got[0].AccountID() != 1 ||
		got[0].Asset() != usd || got[1].Type() != EntryFee {
		t.Fatalf("Entries() = %+v", got)
	}
	if id, ok := transaction.TradeID(); !ok || id != 7 {
		t.Errorf("TradeID() = %v, %v", id, ok)
	}
	if _, ok := transaction.ExternalRef(); ok {
		t.Error("trade has an external ref")
	}
	if transaction.Kind() != TransactionTrade || transaction.Sequence() != 3 ||
		!transaction.Time().Equal(testTime) || transaction.Time().Location() != time.UTC {
		t.Errorf("transaction = %+v", transaction)
	}
}

func TestTransferTransactions(t *testing.T) {
	usd := newAsset(t, "USD")
	entries := []Entry{newEntry(t, 1, usd, EntryPrincipal, 5), newEntry(t, 2, usd, EntryPrincipal, -5)}
	builders := map[TransactionKind]func(string, int64, time.Time, []Entry) (Transaction, error){
		TransactionDeposit:    NewDepositTransaction,
		TransactionWithdrawal: NewWithdrawalTransaction,
	}
	for kind, build := range builders {
		transaction, err := build(" ref-1 ", 1, testTime, entries)
		if err != nil {
			t.Fatal(err)
		}
		if ref, ok := transaction.ExternalRef(); !ok || ref != "ref-1" || transaction.Kind() != kind {
			t.Errorf("transaction = %+v", transaction)
		}
		if _, ok := transaction.TradeID(); ok {
			t.Error("transfer has a trade ID")
		}
		if _, err := build(" ", 1, testTime, entries); !errors.Is(err, domain.ErrInvalidExternalRef) {
			t.Errorf("ref error = %v", err)
		}
	}
}

func TestTransactionRejectsBadInput(t *testing.T) {
	usd := newAsset(t, "USD")
	entry := newEntry(t, 1, usd, EntryPrincipal, 5)
	again := newEntry(t, 1, usd, EntryPrincipal, -2)
	valid := []Entry{entry}
	tests := []struct {
		name     string
		tradeID  domain.TradeID
		sequence int64
		at       time.Time
		entries  []Entry
		err      error
	}{
		{"trade ID", 0, 1, testTime, valid, ErrInvalidTradeID},
		{"sequence", 1, 0, testTime, valid, ErrInvalidSequence},
		{"time", 1, 1, time.Time{}, valid, ErrInvalidTime},
		{"no entries", 1, 1, testTime, nil, ErrNoEntries},
		{"zero entry", 1, 1, testTime, []Entry{{}}, ErrInvalidEntryAccount},
		{"duplicate", 1, 1, testTime, []Entry{entry, again}, ErrDuplicateEntry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewTradeTransaction(tt.tradeID, tt.sequence, tt.at, tt.entries); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestDBValues(t *testing.T) {
	for want, value := range map[string]interface{ DBValue() (string, error) }{
		"principal": EntryPrincipal, "fee": EntryFee,
		"trade": TransactionTrade, "deposit": TransactionDeposit, "withdrawal": TransactionWithdrawal,
	} {
		if got, err := value.DBValue(); err != nil || got != want {
			t.Errorf("DBValue() = %q, %v, want %q", got, err, want)
		}
	}
	if _, err := EntryType(0).DBValue(); !errors.Is(err, ErrInvalidEntryType) {
		t.Errorf("entry type error = %v", err)
	}
	if _, err := TransactionKind(0).DBValue(); err == nil {
		t.Error("zero kind has a DB value")
	}
}
