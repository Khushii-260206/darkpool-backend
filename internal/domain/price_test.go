package domain

import (
	"errors"
	"math"
	"testing"
)

func newPriceTestSymbol(t *testing.T) Symbol {
	t.Helper()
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
	return symbol
}

func TestNewPrice(t *testing.T) {
	symbol := newPriceTestSymbol(t)
	maxTickAlignedPrice := int64(math.MaxInt64) - int64(uint64(math.MaxInt64)%symbol.TickSize())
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
			name:          "invalid zero value symbol",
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
		{
			name:          "maximum tick aligned int64 price",
			symbol:        symbol,
			units:         maxTickAlignedPrice,
			expectedUnits: maxTickAlignedPrice,
		},
		{
			name:          "maximum int64 is not tick aligned",
			symbol:        symbol,
			units:         math.MaxInt64,
			expectedError: ErrPriceNotOnTick,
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
			if price.Symbol() != tt.symbol {
				t.Errorf("expected symbol %+v, got %+v", tt.symbol, price.Symbol())
			}
			if !price.IsValid() {
				t.Error("expected constructed price to be valid")
			}
		})
	}
}

func TestNewPricePreservesSymbolConfiguration(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	config := SymbolConfig{
		MinQuantity:  100,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 500,
		Status:       SymbolStatusTrading,
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		1_000_000,
		1,
		config,
	)
	if err != nil {
		t.Fatal(err)
	}
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatalf("NewPrice() error = %v", err)
	}
	if price.Symbol() != symbol {
		t.Error("NewPrice() did not preserve the original symbol configuration")
	}
}

func TestPriceGetters(t *testing.T) {
	symbol := newPriceTestSymbol(t)
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatalf("NewPrice() error = %v", err)
	}
	if price.Symbol() != symbol {
		t.Error("Symbol() returned incorrect symbol")
	}
	if price.Units() != 60_000_000_000 {
		t.Errorf("Units() = %d, want %d", price.Units(), int64(60_000_000_000))
	}
}

func TestPriceIsValid(t *testing.T) {
	symbol := newPriceTestSymbol(t)
	tests := []struct {
		name  string
		price Price
		want  bool
	}{
		{
			name: "valid price",
			price: Price{
				symbol: symbol,
				units:  60_000_000_000,
			},
			want: true,
		},
		{
			name:  "zero value price",
			price: Price{},
			want:  false,
		},
		{
			name: "zero price",
			price: Price{
				symbol: symbol,
				units:  0,
			},
			want: false,
		},
		{
			name: "negative price",
			price: Price{
				symbol: symbol,
				units:  -1,
			},
			want: false,
		},
		{
			name: "price not aligned to tick",
			price: Price{
				symbol: symbol,
				units:  60_000_500_000,
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.price.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}
