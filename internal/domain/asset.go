package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrEmptyAssetCode        = errors.New("asset code cannot be empty")
	ErrInvalidAssetCode      = errors.New("asset code must contain only uppercase ASCII letters and digits")
	ErrAssetCodeTooLong      = errors.New("asset code cannot exceed 16 characters")
	ErrEmptyAssetName        = errors.New("asset name cannot be empty")
	ErrAssetNameTooLong      = errors.New("asset name cannot exceed 64 characters")
	ErrInvalidAssetName      = errors.New("asset name has invalid characters")
	ErrInvalidAssetPrecision = errors.New("asset precision must be between 0 and 8")
)

const (
	MaxAssetCodeLength = 16
	MaxAssetNameLength = 64
	MaxAssetPrecision  = 8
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
	if len(code) > MaxAssetCodeLength {
		return Asset{}, ErrAssetCodeTooLong
	}
	if name == "" {
		return Asset{}, ErrEmptyAssetName
	}
	if !isStorableText(name) {
		return Asset{}, ErrInvalidAssetName
	}
	if utf8.RuneCountInString(name) > MaxAssetNameLength {
		return Asset{}, ErrAssetNameTooLong
	}
	if precision > MaxAssetPrecision {
		return Asset{}, ErrInvalidAssetPrecision
	}
	return Asset{
		code:      code,
		name:      name,
		precision: precision,
	}, nil
}

func isStorableText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

func isValidAssetCode(code string) bool {
	if code == "" {
		return false
	}
	for _, ch := range code {
		if (ch < 'A' || ch > 'Z') &&
			(ch < '0' || ch > '9') {
			return false
		}
	}
	return true
}

func (a Asset) IsValid() bool {
	return a.code != "" &&
		len(a.code) <= MaxAssetCodeLength &&
		isValidAssetCode(a.code) &&
		a.name != "" &&
		a.name == strings.TrimSpace(a.name) &&
		isStorableText(a.name) &&
		utf8.RuneCountInString(a.name) <= MaxAssetNameLength &&
		a.precision <= MaxAssetPrecision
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
