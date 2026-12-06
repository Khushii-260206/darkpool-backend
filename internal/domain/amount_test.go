package domain

import (
	"errors"
	"testing"
)

func TestNewAmount(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}

	tests := []struct {
		name          string
		asset         Asset
		units         int64
		expectedError error
		expectedUnits int64
	}{
		{
			name:          "valid positive amount",
			asset:         btc,
			units:         50_000_000,
			expectedUnits: 50_000_000,
		},
		{
			name:          "zero amount",
			asset:         btc,
			units:         0,
			expectedUnits: 0,
		},
		{
			name:          "invalid asset",
			asset:         Asset{},
			units:         100,
			expectedError: ErrInvalidAmountAsset,
		},
		{
			name:          "negative amount",
			asset:         btc,
			units:         -100,
			expectedError: ErrNegativeAmount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			amount, err := NewAmount(tt.asset, tt.units)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
			} else if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected error %v, got %v", tt.expectedError, err)
			}
			if tt.expectedError != nil {
				return
			}
			if amount.Units() != tt.expectedUnits {
				t.Errorf("expected units %d, got %d", tt.expectedUnits, amount.units)
			}
			if amount.Asset().Code() != btc.Code() {
				t.Errorf("expected asset %q, got %q", btc.Code(), amount.Asset().Code())
			}
		})
	}
}

func TestAmountAdd(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}

	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}

	btcWithDifferentPrecision, err := NewAsset("BTC", "Bitcoin", 6)
	if err != nil {
		t.Fatalf("failed to create alternate BTC asset: %v", err)
	}

	maxInt64 := int64(^uint64(0) >> 1)

	tests := []struct {
		name          string
		first         Amount
		second        Amount
		expectedUnits int64
		expectedError error
	}{
		{
			name:          "add two positive amounts",
			first:         Amount{asset: btc, units: 10},
			second:        Amount{asset: btc, units: 20},
			expectedUnits: 30,
		},
		{
			name:          "add zero amount",
			first:         Amount{asset: btc, units: 0},
			second:        Amount{asset: btc, units: 20},
			expectedUnits: 20,
		},
		{
			name:          "different assets",
			first:         Amount{asset: btc, units: 10},
			second:        Amount{asset: usdt, units: 20},
			expectedError: ErrAmountAssetMismatch,
		},
		{
			name:          "same code but different asset definitions",
			first:         Amount{asset: btc, units: 10},
			second:        Amount{asset: btcWithDifferentPrecision, units: 20},
			expectedError: ErrAmountAssetMismatch,
		},
		{
			name:          "addition overflow",
			first:         Amount{asset: btc, units: maxInt64},
			second:        Amount{asset: btc, units: 1},
			expectedError: ErrAmountOverflow,
		},
		{
			name:          "invalid zero value amount",
			first:         Amount{},
			second:        Amount{asset: btc, units: 20},
			expectedError: ErrInvalidAmountAsset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firstUnitsBefore := tt.first.Units()
			secondUnitsBefore := tt.second.Units()

			result, err := tt.first.Add(tt.second)
			if tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if result.Units() != tt.expectedUnits {
				t.Errorf("expected units %d, got %d", tt.expectedUnits, result.Units())
			}
			if result.Asset() != btc {
				t.Errorf("expected asset %+v, got %+v", btc, result.Asset())
			}
			if tt.first.Units() != firstUnitsBefore {
				t.Error("first amount was modified")
			}

			if tt.second.Units() != secondUnitsBefore {
				t.Error("second amount was modified")
			}
		})
	}
}

func TestAmountSubtract(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}
	btcWithDifferentPrecision, err := NewAsset("BTC", "Bitcoin", 6)
	if err != nil {
		t.Fatalf("failed to create alternate BTC asset: %v", err)
	}

	tests := []struct {
		name          string
		first         Amount
		second        Amount
		expectedUnits int64
		expectedError error
	}{
		{
			name:          "subtract positive amounts",
			first:         Amount{asset: btc, units: 100},
			second:        Amount{asset: btc, units: 30},
			expectedUnits: 70,
		},
		{
			name:          "subtract zero",
			first:         Amount{asset: btc, units: 100},
			second:        Amount{asset: btc, units: 0},
			expectedUnits: 100,
		},
		{
			name:          "subtract equal amounts",
			first:         Amount{asset: btc, units: 30},
			second:        Amount{asset: btc, units: 30},
			expectedUnits: 0,
		},
		{
			name:          "insufficient amount",
			first:         Amount{asset: btc, units: 30},
			second:        Amount{asset: btc, units: 100},
			expectedError: ErrInsufficientAmount,
		},
		{
			name:          "different assets",
			first:         Amount{asset: btc, units: 100},
			second:        Amount{asset: usdt, units: 30},
			expectedError: ErrAmountAssetMismatch,
		},
		{
			name:          "same code but different asset definitions",
			first:         Amount{asset: btc, units: 100},
			second:        Amount{asset: btcWithDifferentPrecision, units: 30},
			expectedError: ErrAmountAssetMismatch,
		},
		{
			name:          "invalid zero value amount",
			first:         Amount{},
			second:        Amount{asset: btc, units: 30},
			expectedError: ErrInvalidAmountAsset,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firstUnitsBefore := tt.first.Units()
			secondUnitsBefore := tt.second.Units()
			result, err := tt.first.Subtract(tt.second)
			if tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if result.Units() != tt.expectedUnits {
				t.Errorf("expected units %d, got %d", tt.expectedUnits, result.Units())
			}
			if result.Asset() != btc {
				t.Errorf("expected asset %+v, got %+v", btc, result.Asset())
			}
			if tt.first.Units() != firstUnitsBefore {
				t.Error("first amount was modified")
			}
			if tt.second.Units() != secondUnitsBefore {
				t.Error("second amount was modified")
			}
		})
	}
}
