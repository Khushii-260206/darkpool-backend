package domain

import (
	"errors"
	"strings"
)

var (
	ErrEmptyAssetCode        = errors.New("asset code cannot be empty")
	ErrInvalidAssetCode      = errors.New("asset code must contain only uppercase ASCII letters and digits")
	ErrEmptyAssetName        = errors.New("asset name cannot be empty")
	ErrInvalidAssetPrecision = errors.New("asset precision must be between 0 and 18")
)

type Asset struct {
	code      string
	name      string
	precision uint8
}

func NewAsset(code, name string, precision uint8) (Asset, error) {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if code == "" {
		return Asset{}, ErrEmptyAssetCode
	}
	if !isValidAssetCode(code) {
		return Asset{}, ErrInvalidAssetCode
	}
	if name == "" {
		return Asset{}, ErrEmptyAssetName
	}
	if precision > 18 {
		return Asset{}, ErrInvalidAssetPrecision
	}
	return Asset{
		code:      code,
		name:      name,
		precision: precision,
	}, nil
}

func isValidAssetCode(code string) bool {
	for _, ch := range code {
		if !((ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9')) {
			return false
		}
	}
	return true
}

func (a Asset) Code() string {
	return a.code
}

func (a Asset) Name() string {
	return a.name
}

func (a Asset) Precision() uint8 {
	return a.precision
}
