package domain

import (
	"errors"
	"testing"
)

func newQuantityTestSymbol(t *testing.T) Symbol {
	t.Helper()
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
	return symbol
}

func newQuantityTestSymbolWithLimits(
	t *testing.T,
	minQuantity uint64,
	maxQuantity uint64,
) Symbol {
	t.Helper()
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		1_000_000,
		10_000,
		SymbolConfig{
			MinQuantity: minQuantity,
			MaxQuantity: maxQuantity,
			Status:      SymbolStatusTrading,
		},
	)
	if err != nil {
		t.Fatalf("failed to create configured symbol: %v", err)
	}
	return symbol
}

func TestNewQuantity(t *testing.T) {
	symbol := newQuantityTestSymbol(t)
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
			name:          "invalid zero value symbol",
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
			if quantity.Symbol() != tt.symbol {
				t.Errorf("expected symbol %+v, got %+v", tt.symbol, quantity.Symbol())
			}
			if !quantity.IsValid() {
				t.Error("expected constructed quantity to be valid")
			}
		})
	}
}

func TestNewQuantityEnforcesSymbolLimits(t *testing.T) {
	symbol := newQuantityTestSymbolWithLimits(t, 10_000, 1_000_000)
	tests := []struct {
		name          string
		units         int64
		expectedError error
	}{
		{
			name:  "minimum quantity",
			units: 10_000,
		},
		{
			name:  "quantity within limits",
			units: 500_000,
		},
		{
			name:  "maximum quantity",
			units: 1_000_000,
		},
		{
			name:          "below minimum quantity",
			units:         0,
			expectedError: ErrInvalidQuantity,
		},
		{
			name:          "above maximum quantity",
			units:         1_010_000,
			expectedError: ErrInvalidQuantity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewQuantity(symbol, tt.units)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected error %v, got %v", tt.expectedError, err)
			}
		})
	}
}

func TestNewQuantityPreservesSymbolConfiguration(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	config := SymbolConfig{
		MinQuantity:  10_000,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 500,
		Status:       SymbolStatusTrading,
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		1_000_000,
		10_000,
		config,
	)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := NewQuantity(symbol, 50_000)
	if err != nil {
		t.Fatalf("NewQuantity() error = %v", err)
	}
	if quantity.Symbol() != symbol {
		t.Error("NewQuantity() did not preserve the original symbol configuration")
	}
}

func TestQuantityGetters(t *testing.T) {
	symbol := newQuantityTestSymbol(t)
	quantity, err := NewQuantity(symbol, 50_000_000)
	if err != nil {
		t.Fatalf("NewQuantity() error = %v", err)
	}
	if quantity.Symbol() != symbol {
		t.Error("Symbol() returned incorrect symbol")
	}
	if quantity.Units() != 50_000_000 {
		t.Errorf("Units() = %d, want %d", quantity.Units(), int64(50_000_000))
	}
}

func TestQuantityIsValid(t *testing.T) {
	symbol := newQuantityTestSymbol(t)
	tests := []struct {
		name     string
		quantity Quantity
		want     bool
	}{
		{
			name: "valid quantity",
			quantity: Quantity{
				symbol: symbol,
				units:  50_000_000,
			},
			want: true,
		},
		{
			name:     "zero value quantity",
			quantity: Quantity{},
			want:     false,
		},
		{
			name: "zero units",
			quantity: Quantity{
				symbol: symbol,
				units:  0,
			},
			want: false,
		},
		{
			name: "negative units",
			quantity: Quantity{
				symbol: symbol,
				units:  -1,
			},
			want: false,
		},
		{
			name: "quantity not aligned to lot",
			quantity: Quantity{
				symbol: symbol,
				units:  50_005_000,
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.quantity.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}
