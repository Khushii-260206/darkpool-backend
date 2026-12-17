package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewAsset(t *testing.T) {
	tests := []struct {
		name          string
		code          string
		assetName     string
		precision     uint8
		expectedError error
		expectedCode  string
		expectedName  string
	}{
		{
			name:         "valid Bitcoin asset",
			code:         "BTC",
			assetName:    "Bitcoin",
			precision:    8,
			expectedCode: "BTC",
			expectedName: "Bitcoin",
		},
		{
			name:         "valid maximum precision asset",
			code:         "ETH",
			assetName:    "Ethereum",
			precision:    8,
			expectedCode: "ETH",
			expectedName: "Ethereum",
		},
		{
			name:         "valid zero precision",
			code:         "USDT",
			assetName:    "Tether",
			precision:    0,
			expectedCode: "USDT",
			expectedName: "Tether",
		},
		{
			name:          "empty code",
			code:          "",
			assetName:     "Bitcoin",
			precision:     8,
			expectedError: ErrEmptyAssetCode,
		},
		{
			name:          "lowercase code",
			code:          "btc",
			assetName:     "Bitcoin",
			precision:     8,
			expectedError: ErrInvalidAssetCode,
		},
		{
			name:          "code with special characters",
			code:          "BTC-USD",
			assetName:     "Bitcoin",
			precision:     8,
			expectedError: ErrInvalidAssetCode,
		},
		{
			name:          "empty name",
			code:          "BTC",
			assetName:     "   ",
			precision:     8,
			expectedError: ErrEmptyAssetName,
		},
		{
			name:          "precision above limit",
			code:          "BTC",
			assetName:     "Bitcoin",
			precision:     9,
			expectedError: ErrInvalidAssetPrecision,
		},
		{
			name:         "maximum valid code length",
			code:         "ABCDEFGHIJKLMNOP",
			assetName:    "Valid asset",
			precision:    8,
			expectedCode: "ABCDEFGHIJKLMNOP",
			expectedName: "Valid asset",
		},
		{
			name:          "code exceeds maximum length",
			code:          "ABCDEFGHIJKLMNOPQ",
			assetName:     "Valid asset",
			precision:     8,
			expectedError: ErrAssetCodeTooLong,
		},
		{
			name:         "maximum valid name length",
			code:         "BTC",
			assetName:    strings.Repeat("A", 64),
			precision:    8,
			expectedName: strings.Repeat("A", 64),
			expectedCode: "BTC",
		},
		{
			name:          "name exceeds maximum length",
			code:          "BTC",
			assetName:     strings.Repeat("A", 65),
			precision:     8,
			expectedError: ErrAssetNameTooLong,
		},
		{
			name:         "unicode name within character limit",
			code:         "BTC",
			assetName:    strings.Repeat("é", 64),
			precision:    8,
			expectedName: strings.Repeat("é", 64),
			expectedCode: "BTC",
		},
		{
			name:          "unicode name exceeds character limit",
			code:          "BTC",
			assetName:     strings.Repeat("é", 65),
			precision:     8,
			expectedError: ErrAssetNameTooLong,
		},
		{
			name:         "surrounding whitespace",
			code:         " BTC ",
			assetName:    " Bitcoin ",
			precision:    8,
			expectedCode: "BTC",
			expectedName: "Bitcoin",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asset, err := NewAsset(tt.code, tt.assetName, tt.precision)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
			} else {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if asset.Code() != tt.expectedCode {
				t.Errorf("expected code %q, got %q", tt.expectedCode, asset.Code())
			}
			if asset.Name() != tt.expectedName {
				t.Errorf("expected name %q, got %q", tt.expectedName, asset.Name())
			}
			if asset.Precision() != tt.precision {
				t.Errorf("expected precision %d, got %d", tt.precision, asset.Precision())
			}
			if !asset.IsValid() {
				t.Error("expected constructed asset to be valid")
			}
		})
	}
}

func TestAssetIsValid(t *testing.T) {
	validAsset, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		asset Asset
		want  bool
	}{
		{
			name:  "valid asset",
			asset: validAsset,
			want:  true,
		},
		{
			name:  "zero value asset",
			asset: Asset{},
			want:  false,
		},
		{
			name: "empty code",
			asset: Asset{
				code:      "",
				name:      "Bitcoin",
				precision: 8,
			},
			want: false,
		},
		{
			name: "lowercase code",
			asset: Asset{
				code:      "btc",
				name:      "Bitcoin",
				precision: 8,
			},
			want: false,
		},
		{
			name: "special characters in code",
			asset: Asset{
				code:      "BTC-USD",
				name:      "Bitcoin",
				precision: 8,
			},
			want: false,
		},
		{
			name: "code exceeds maximum length",
			asset: Asset{
				code:      "ABCDEFGHIJKLMNOPQ",
				name:      "Bitcoin",
				precision: 8,
			},
			want: false,
		},
		{
			name: "empty name",
			asset: Asset{
				code:      "BTC",
				name:      "",
				precision: 8,
			},
			want: false,
		},
		{
			name: "whitespace-only name",
			asset: Asset{
				code:      "BTC",
				name:      "   ",
				precision: 8,
			},
			want: false,
		},
		{
			name: "name with surrounding whitespace",
			asset: Asset{
				code:      "BTC",
				name:      " Bitcoin ",
				precision: 8,
			},
			want: false,
		},
		{
			name: "name exceeds maximum length",
			asset: Asset{
				code:      "BTC",
				name:      strings.Repeat("A", 65),
				precision: 8,
			},
			want: false,
		},
		{
			name: "maximum valid name length",
			asset: Asset{
				code:      "BTC",
				name:      strings.Repeat("A", 64),
				precision: 8,
			},
			want: true,
		},
		{
			name: "maximum valid precision",
			asset: Asset{
				code:      "ETH",
				name:      "Ethereum",
				precision: 8,
			},
			want: true,
		},
		{
			name: "zero precision",
			asset: Asset{
				code:      "USDT",
				name:      "Tether",
				precision: 0,
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.asset.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsValidAssetCode(t *testing.T) {
	tests := []struct {
		code string
		want bool
	}{
		{"BTC", true},
		{"ETH", true},
		{"USDT", true},
		{"BTC2", true},
		{"ABCDEFGHIJKLMNOP", true},
		{"", false},
		{"btc", false},
		{"Btc", false},
		{"BTC-USD", false},
		{"BTC_USD", false},
		{"BTC USD", false},
		{"BTC.USD", false},
		{"ÄBC", false},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			if got := isValidAssetCode(tt.code); got != tt.want {
				t.Errorf("isValidAssetCode(%q) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}
