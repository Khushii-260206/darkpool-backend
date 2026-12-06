package domain

import (
	"errors"
	"testing"
)

func TestNewQuantity(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}

	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}

	symbol, err := NewSymbol("BTC-USDT", btc, usdt, 1_000_000, 10_000)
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
			name:          "valid quantity",
			symbol:        symbol,
			units:         50_000_000,
			expectedUnits: 50_000_000,
		},
		{
			name:          "zero quantity",
			symbol:        symbol,
			units:         0,
			expectedError: ErrInvalidQuantity,
		},
		{
			name:          "negative quantity",
			symbol:        symbol,
			units:         -100,
			expectedError: ErrInvalidQuantity,
		},
		{
			name:          "quantity not on lot",
			symbol:        symbol,
			units:         50_005_000,
			expectedError: ErrQuantityNotOnLot,
		},
		{
			name:          "invalid symbol",
			symbol:        Symbol{},
			units:         50_000_000,
			expectedError: ErrInvalidQuantitySymbol,
		},
		{
			name:          "minimum valid lot",
			symbol:        symbol,
			units:         10_000,
			expectedUnits: 10_000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quantity, err := NewQuantity(tt.symbol, tt.units)
			if tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if quantity.Units() != tt.expectedUnits {
				t.Errorf("expected units %d, got %d", tt.expectedUnits, quantity.Units())
			}
			if quantity.Symbol() != symbol {
				t.Errorf("expected symbol %+v, got %+v", symbol, quantity.Symbol())
			}
		})
	}
}
