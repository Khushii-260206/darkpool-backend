package domain

import (
	"errors"
	"math"
	"testing"
)

func notionalTestSymbol(t *testing.T, basePrecision uint8, tick, lot uint64) Symbol {
	t.Helper()
	base, err := NewAsset("BTC", "Bitcoin", basePrecision)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbol("BTC-USD", base, quote, tick, lot)
	if err != nil {
		t.Fatal(err)
	}
	return symbol
}

func TestQuoteNotional(t *testing.T) {
	// 1 BTC = 100_000_000 base units; price is 50_000.00 USD = 5_000_000 cents per BTC.
	symbol := notionalTestSymbol(t, 8, 1, 1)
	oneBTC := int64(100_000_000)

	tests := []struct {
		name    string
		price   int64
		qty     int64
		want    int64
		wantErr error
	}{
		{"one whole base unit", 5_000_000, oneBTC, 5_000_000, nil},
		{"two and a half base units", 5_000_000, 250_000_000, 12_500_000, nil},
		{"fractional but exact", 5_000_000, 20, 1, nil},
		{"inexact is rejected", 5_000_001, 1, 0, ErrInexactNotional},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			price, err := NewPrice(symbol, tt.price)
			if err != nil {
				t.Fatal(err)
			}
			qty, err := NewQuantity(symbol, tt.qty)
			if err != nil {
				t.Fatal(err)
			}
			got, err := QuoteNotional(price, qty)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got.Units() != tt.want {
				t.Errorf("units = %d, want %d", got.Units(), tt.want)
			}
			if got.Asset() != symbol.QuoteAsset() {
				t.Errorf("asset = %v, want quote asset", got.Asset())
			}
		})
	}
}

func TestQuoteNotionalOverflow(t *testing.T) {
	symbol := notionalTestSymbol(t, 0, 1, 1)
	price, _ := NewPrice(symbol, math.MaxInt64)
	qty, _ := NewQuantity(symbol, 2)
	if _, err := QuoteNotional(price, qty); !errors.Is(err, ErrNotionalOverflow) {
		t.Fatalf("error = %v, want %v", err, ErrNotionalOverflow)
	}
	// Largest representable result is accepted.
	qty, _ = NewQuantity(symbol, 1)
	got, err := QuoteNotional(price, qty)
	if err != nil || got.Units() != math.MaxInt64 {
		t.Fatalf("got %d, %v; want MaxInt64", got.Units(), err)
	}
}

func TestQuoteNotionalZeroPrecision(t *testing.T) {
	symbol := notionalTestSymbol(t, 0, 1, 1)
	price, _ := NewPrice(symbol, 7)
	qty, _ := NewQuantity(symbol, 3)
	got, err := QuoteNotional(price, qty)
	if err != nil || got.Units() != 21 {
		t.Fatalf("got %v, %v; want 21", got.Units(), err)
	}
}

func TestQuoteNotionalInvalidInputs(t *testing.T) {
	symbol := notionalTestSymbol(t, 8, 1, 1)
	price, _ := NewPrice(symbol, 100)
	qty, _ := NewQuantity(symbol, 100)

	if _, err := QuoteNotional(Price{}, qty); !errors.Is(err, ErrInvalidPrice) {
		t.Errorf("zero price: got %v", err)
	}
	if _, err := QuoteNotional(price, Quantity{}); !errors.Is(err, ErrInvalidQuantity) {
		t.Errorf("zero quantity: got %v", err)
	}

	other := notionalTestSymbol(t, 6, 1, 1)
	otherQty, _ := NewQuantity(other, 100)
	if _, err := QuoteNotional(price, otherQty); !errors.Is(err, ErrNotionalSymbolMismatch) {
		t.Errorf("symbol mismatch: got %v", err)
	}
}
