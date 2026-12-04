package domain

import (
	"errors"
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
			name:         "valid Ethereum asset",
			code:         "ETH",
			assetName:    "Ethereum",
			precision:    18,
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
			precision:     19,
			expectedError: ErrInvalidAssetPrecision,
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
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected error %v, got %v", tt.expectedError, err)
			}
			if tt.expectedError != nil {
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
		})
	}
}
