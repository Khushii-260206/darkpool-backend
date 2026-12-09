package domain

import (
	"errors"
	"math"
)

var (
	ErrInvalidAmountAsset  = errors.New("amount asset is invalid")
	ErrNegativeAmount      = errors.New("amount units cannot be negative")
	ErrAmountAssetMismatch = errors.New("cannot operate on amounts of different assets")
	ErrAmountOverflow      = errors.New("amount addition overflow")
	ErrInsufficientAmount  = errors.New("insufficient amount for subtraction")
)

type Amount struct {
	asset Asset
	units int64
}

func NewAmount(asset Asset, units int64) (Amount, error) {
	if !isValidAmountAsset(asset) {
		return Amount{}, ErrInvalidAmountAsset
	}
	if units < 0 {
		return Amount{}, ErrNegativeAmount
	}
	return Amount{
		asset: asset,
		units: units,
	}, nil
}

func isValidAmountAsset(asset Asset) bool {
	_, err := NewAsset(
		asset.Code(),
		asset.Name(),
		asset.Precision(),
	)
	return err == nil
}

func (a Amount) IsValid() bool {
	return isValidAmountAsset(a.asset) && a.units >= 0
}

func (a Amount) Asset() Asset {
	return a.asset
}

func (a Amount) Units() int64 {
	return a.units
}

func (a Amount) Add(other Amount) (Amount, error) {
	if !a.IsValid() {
		if !isValidAmountAsset(a.asset) {
			return Amount{}, ErrInvalidAmountAsset
		}
		return Amount{}, ErrNegativeAmount
	}
	if !other.IsValid() {
		if !isValidAmountAsset(other.asset) {
			return Amount{}, ErrInvalidAmountAsset
		}
		return Amount{}, ErrNegativeAmount
	}
	if a.asset != other.asset {
		return Amount{}, ErrAmountAssetMismatch
	}
	if a.units > math.MaxInt64-other.units {
		return Amount{}, ErrAmountOverflow
	}
	return Amount{
		asset: a.asset,
		units: a.units + other.units,
	}, nil
}

func (a Amount) Subtract(other Amount) (Amount, error) {
	if !a.IsValid() {
		if !isValidAmountAsset(a.asset) {
			return Amount{}, ErrInvalidAmountAsset
		}
		return Amount{}, ErrNegativeAmount
	}
	if !other.IsValid() {
		if !isValidAmountAsset(other.asset) {
			return Amount{}, ErrInvalidAmountAsset
		}
		return Amount{}, ErrNegativeAmount
	}
	if a.asset != other.asset {
		return Amount{}, ErrAmountAssetMismatch
	}
	if a.units < other.units {
		return Amount{}, ErrInsufficientAmount
	}
	return Amount{
		asset: a.asset,
		units: a.units - other.units,
	}, nil
}
