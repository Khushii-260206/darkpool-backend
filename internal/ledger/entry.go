package ledger

import (
	"errors"
	"math"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidEntryAccount = errors.New("entry account is invalid")
	ErrInvalidEntryAsset   = errors.New("entry asset is invalid")
	ErrInvalidEntryType    = errors.New("entry type is invalid")
	ErrInvalidEntryDelta   = errors.New("entry delta is zero or out of range")
)

type EntryType uint8

const (
	EntryPrincipal EntryType = iota + 1
	EntryFee
)

func (t EntryType) IsValid() bool {
	return t == EntryPrincipal || t == EntryFee
}

func (t EntryType) DBValue() (string, error) {
	switch t {
	case EntryPrincipal:
		return "principal", nil
	case EntryFee:
		return "fee", nil
	default:
		return "", ErrInvalidEntryType
	}
}

type Entry struct {
	accountID domain.AccountID
	asset     domain.Asset
	entryType EntryType
	delta     int64
}

func NewEntry(accountID domain.AccountID, asset domain.Asset, entryType EntryType, delta int64) (Entry, error) {
	entry := Entry{accountID: accountID, asset: asset, entryType: entryType, delta: delta}
	if err := entry.validate(); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func (e Entry) validate() error {
	switch {
	case !e.accountID.IsValid():
		return ErrInvalidEntryAccount
	case !e.asset.IsValid():
		return ErrInvalidEntryAsset
	case !e.entryType.IsValid():
		return ErrInvalidEntryType
	case e.delta == 0 || e.delta == math.MinInt64:
		return ErrInvalidEntryDelta
	}
	return nil
}

func (e Entry) AccountID() domain.AccountID {
	return e.accountID
}

func (e Entry) Asset() domain.Asset {
	return e.asset
}

func (e Entry) Type() EntryType {
	return e.entryType
}

func (e Entry) Delta() int64 {
	return e.delta
}
