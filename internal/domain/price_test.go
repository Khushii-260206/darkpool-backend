package domain

import (
	"errors"
	"testing"
)

func TestNewPrice(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}

	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}

	symbol, err := NewSymbol("BTC-USDT", btc, usdt, 1_000_000, 1)
	if err != nil {
		t.Fatalf("failed to create symbol: %v", err)
	}

	tests := []struct {
		name          string
		symbol        Symbol
		units         int64
		expectedError error
		expectedUnits int64
	}{
		{
			name:          "valid price",
			symbol:        symbol,
			units:         60_000_000_000,
			expectedUnits: 60_000_000_000,
		},
		{
			name:          "zero price",
			symbol:        symbol,
			units:         0,
			expectedError: ErrInvalidPrice,
		},
		{
			name:          "negative price",
			symbol:        symbol,
			units:         -100,
			expectedError: ErrInvalidPrice,
		},
		{
			name:          "price not on tick",
			symbol:        symbol,
			units:         60_000_500_000,
			expectedError: ErrPriceNotOnTick,
		},
		{
			name:          "invalid symbol",
			symbol:        Symbol{},
			units:         60_000_000_000,
			expectedError: ErrInvalidPriceSymbol,
		},
		{
			name:          "minimum valid tick",
			symbol:        symbol,
			units:         1_000_000,
			expectedUnits: 1_000_000,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			price, err := NewPrice(tt.symbol, tt.units)
			if tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if price.Units() != tt.expectedUnits {
				t.Errorf("expected units %d, got %d", tt.expectedUnits, price.Units())
			}
			if price.Symbol() != symbol {
				t.Errorf("expected symbol %+v, got %+v", symbol, price.Symbol())
			}
		})
	}
}
