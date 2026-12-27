package ledger

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrNoEntries       = errors.New("transaction has no entries")
	ErrDuplicateEntry  = errors.New("transaction repeats an account, asset and entry type")
	ErrInvalidTradeID  = errors.New("transaction trade ID is invalid")
	ErrInvalidSequence = errors.New("transaction sequence must be positive")
	ErrInvalidTime     = errors.New("transaction time is required")
	ErrUnbalanced      = errors.New("transaction entries do not sum to zero per asset")
	ErrMixedAsset      = errors.New("transaction uses two definitions of one asset")
)

type TransactionKind uint8

const (
	TransactionTrade TransactionKind = iota + 1
	TransactionDeposit
	TransactionWithdrawal
)

func (k TransactionKind) DBValue() (string, error) {
	switch k {
	case TransactionTrade:
		return "trade", nil
	case TransactionDeposit:
		return "deposit", nil
	case TransactionWithdrawal:
		return "withdrawal", nil
	default:
		return "", errors.New("transaction kind is invalid")
	}
}

type Transaction struct {
	kind        TransactionKind
	tradeID     domain.TradeID
	externalRef string
	sequence    int64
	at          time.Time
	entries     []Entry
}

func NewTradeTransaction(tradeID domain.TradeID, sequence int64, at time.Time, entries []Entry) (Transaction, error) {
	if !tradeID.IsValid() {
		return Transaction{}, ErrInvalidTradeID
	}
	return newTransaction(Transaction{kind: TransactionTrade, tradeID: tradeID, sequence: sequence, at: at}, entries)
}

func NewDepositTransaction(externalRef string, sequence int64, at time.Time, entries []Entry) (Transaction, error) {
	return newTransfer(TransactionDeposit, externalRef, sequence, at, entries)
}

func NewWithdrawalTransaction(externalRef string, sequence int64, at time.Time, entries []Entry) (Transaction, error) {
	return newTransfer(TransactionWithdrawal, externalRef, sequence, at, entries)
}

func newTransfer(kind TransactionKind, externalRef string, sequence int64, at time.Time, entries []Entry) (Transaction, error) {
	ref, err := domain.NormalizeExternalRef(externalRef)
	if err != nil {
		return Transaction{}, err
	}
	return newTransaction(Transaction{kind: kind, externalRef: ref, sequence: sequence, at: at}, entries)
}

func newTransaction(transaction Transaction, entries []Entry) (Transaction, error) {
	if transaction.sequence <= 0 {
		return Transaction{}, ErrInvalidSequence
	}
	if transaction.at.IsZero() {
		return Transaction{}, ErrInvalidTime
	}
	if len(entries) == 0 {
		return Transaction{}, ErrNoEntries
	}

	type key struct {
		accountID domain.AccountID
		assetCode string
		entryType EntryType
	}
	seen := make(map[key]bool, len(entries))
	for i, entry := range entries {
		if err := entry.validate(); err != nil {
			return Transaction{}, fmt.Errorf("entry %d: %w", i, err)
		}
		id := key{entry.accountID, entry.asset.Code(), entry.entryType}
		if seen[id] {
			return Transaction{}, fmt.Errorf("entry %d: %w", i, ErrDuplicateEntry)
		}
		seen[id] = true
	}
	if err := checkBalanced(entries); err != nil {
		return Transaction{}, err
	}

	transaction.at = transaction.at.UTC()
	transaction.entries = slices.Clone(entries)
	return transaction, nil
}

func checkBalanced(entries []Entry) error {
	type total struct {
		asset domain.Asset
		sum   *big.Int
	}
	totals := make(map[string]total, 2)
	for i, entry := range entries {
		current, exists := totals[entry.asset.Code()]
		if !exists {
			current = total{asset: entry.asset, sum: new(big.Int)}
			totals[entry.asset.Code()] = current
		}
		if current.asset != entry.asset {
			return fmt.Errorf("entry %d: %w", i, ErrMixedAsset)
		}
		current.sum.Add(current.sum, big.NewInt(entry.delta))
	}
	for _, entry := range entries {
		if sum := totals[entry.asset.Code()].sum; sum.Sign() != 0 {
			return fmt.Errorf("%w: %s is off by %s", ErrUnbalanced, entry.asset.Code(), sum)
		}
	}
	return nil
}

func (t Transaction) Kind() TransactionKind {
	return t.kind
}

func (t Transaction) TradeID() (domain.TradeID, bool) {
	return t.tradeID, t.kind == TransactionTrade
}

func (t Transaction) ExternalRef() (string, bool) {
	return t.externalRef, t.kind == TransactionDeposit || t.kind == TransactionWithdrawal
}

func (t Transaction) Sequence() int64 {
	return t.sequence
}

func (t Transaction) Time() time.Time {
	return t.at
}

func (t Transaction) Entries() []Entry {
	return slices.Clone(t.entries)
}
