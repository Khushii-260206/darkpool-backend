package domain

import "errors"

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
	if _, err := NewAsset(
		asset.Code(),
		asset.Name(),
		asset.Precision(),
	); err != nil {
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

func (a Amount) Asset() Asset {
	return a.asset
}

func (a Amount) Units() int64 {
	return a.units
}

func (a Amount) Add(other Amount) (Amount, error) {
	if _, err := NewAmount(a.asset, a.units); err != nil {
		return Amount{}, err
	}
	if _, err := NewAmount(other.asset, other.units); err != nil {
		return Amount{}, err
	}
	if a.asset != other.asset {
		return Amount{}, ErrAmountAssetMismatch
	}
	maxInt64 := int64(^uint64(0) >> 1)
	if a.units > maxInt64-other.units {
		return Amount{}, ErrAmountOverflow
	}

	return Amount{
		asset: a.asset,
		units: a.units + other.units,
	}, nil
}

func (a Amount) Subtract(other Amount) (Amount, error) {
	if _, err := NewAmount(a.asset, a.units); err != nil {
		return Amount{}, err
	}
	if _, err := NewAmount(other.asset, other.units); err != nil {
		return Amount{}, err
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
