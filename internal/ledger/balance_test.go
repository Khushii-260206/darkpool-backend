package ledger

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestTransactionMustBalancePerAsset(t *testing.T) {
	usd, btc := newAsset(t, "USD"), newAsset(t, "BTC")
	otherUSD, err := domain.NewAsset("USD", "USD", 6)
	if err != nil {
		t.Fatal(err)
	}
	line := func(id domain.AccountID, asset domain.Asset, delta int64) Entry {
		return newEntry(t, id, asset, EntryPrincipal, delta)
	}
	tests := []struct {
		name    string
		entries []Entry
		err     error
	}{
		{"balanced", []Entry{line(1, usd, -5), line(2, usd, 5)}, nil},
		{"two assets", []Entry{line(1, usd, -5), line(1, btc, 2), line(2, usd, 5), line(2, btc, -2)}, nil},
		{"single entry", []Entry{line(1, usd, 5)}, ErrUnbalanced},
		{"off by one", []Entry{line(1, usd, -5), line(2, usd, 4)}, ErrUnbalanced},
		{"assets do not offset", []Entry{line(1, usd, -5), line(2, btc, 5)}, ErrUnbalanced},
		{"one asset unbalanced", []Entry{line(1, usd, -5), line(2, usd, 5), line(1, btc, 1)}, ErrUnbalanced},
		{"mixed definitions", []Entry{line(1, usd, -5), line(2, otherUSD, 5)}, ErrMixedAsset},
		{"large but balanced", []Entry{
			line(1, usd, math.MaxInt64), line(2, usd, math.MaxInt64),
			line(3, usd, -math.MaxInt64), line(4, usd, -math.MaxInt64),
		}, nil},
		{"wraps to zero in int64", []Entry{
			line(1, usd, math.MaxInt64), line(2, usd, math.MaxInt64), line(3, usd, 2),
		}, ErrUnbalanced},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transaction, err := NewTradeTransaction(1, 1, testTime, tt.entries)
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			if err != nil && len(transaction.Entries()) != 0 {
				t.Error("rejected transaction has entries")
			}
		})
	}
}

func TestRandomTransactionsBalanceExactly(t *testing.T) {
	random := rand.New(rand.NewPCG(7, 8))
	usd := newAsset(t, "USD")
	for round := range 2_000 {
		var entries []Entry
		var sum int64
		for id := range domain.AccountID(1 + random.IntN(6)) {
			delta := 1 + random.Int64N(1_000)
			if random.IntN(2) == 0 {
				delta = -delta
			}
			sum += delta
			entries = append(entries, newEntry(t, id+1, usd, EntryPrincipal, delta))
		}
		if sum != 0 {
			if _, err := NewTradeTransaction(1, 1, testTime, entries); !errors.Is(err, ErrUnbalanced) {
				t.Fatalf("round %d: unbalanced error = %v", round, err)
			}
			entries = append(entries, newEntry(t, 100, usd, EntryPrincipal, -sum))
		}
		if _, err := NewTradeTransaction(1, 1, testTime, entries); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
}
