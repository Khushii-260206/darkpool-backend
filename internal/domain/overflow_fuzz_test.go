package domain

import (
	"errors"
	"math"
	"testing"
)

func FuzzAmountArithmetic(f *testing.F) {
	asset, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(int64(math.MaxInt64), int64(1))
	f.Add(int64(math.MaxInt64-1), int64(1))
	f.Add(int64(0), int64(0))
	f.Add(int64(100), int64(50))
	f.Fuzz(func(t *testing.T, a, b int64) {
		if a < 0 || b < 0 {
			return
		}
		first, err := NewAmount(asset, a)
		if err != nil {
			t.Fatal(err)
		}
		second, err := NewAmount(asset, b)
		if err != nil {
			t.Fatal(err)
		}
		sum, err := first.Add(second)
		if a > math.MaxInt64-b {
			if !errors.Is(err, ErrAmountOverflow) {
				t.Fatalf("Add(%d, %d): got %v, want overflow", a, b, err)
			}
		} else {
			if err != nil {
				t.Fatalf("Add(%d, %d): unexpected error: %v", a, b, err)
			}
			if sum.Units() != a+b {
				t.Fatalf("Add(%d, %d) = %d", a, b, sum.Units())
			}
		}
		difference, err := first.Subtract(second)
		if a < b {
			if !errors.Is(err, ErrInsufficientAmount) {
				t.Fatalf("Subtract(%d, %d): got %v, want insufficient amount", a, b, err)
			}
		} else {
			if err != nil {
				t.Fatalf("Subtract(%d, %d): unexpected error: %v", a, b, err)
			}
			if difference.Units() != a-b {
				t.Fatalf("Subtract(%d, %d) = %d", a, b, difference.Units())
			}
		}
	})
}

func FuzzPriceBounds(f *testing.F) {
	base, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		f.Fatal(err)
	}
	quote, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		f.Fatal(err)
	}
	const tickSize uint64 = 1_000_000
	symbol, err := NewSymbol("BTC-USD", base, quote, tickSize, 1)
	if err != nil {
		f.Fatal(err)
	}
	maxAligned := int64(math.MaxInt64) - int64(uint64(math.MaxInt64)%tickSize)
	f.Add(int64(0))
	f.Add(int64(-1))
	f.Add(int64(1))
	f.Add(int64(tickSize))
	f.Add(maxAligned)
	f.Add(int64(math.MaxInt64))
	f.Add(int64(math.MinInt64))
	f.Fuzz(func(t *testing.T, units int64) {
		price, err := NewPrice(symbol, units)
		switch {
		case units <= 0:
			if !errors.Is(err, ErrInvalidPrice) {
				t.Fatalf("NewPrice(%d): got %v, want ErrInvalidPrice", units, err)
			}
		case uint64(units)%tickSize != 0:
			if !errors.Is(err, ErrPriceNotOnTick) {
				t.Fatalf("NewPrice(%d): got %v, want ErrPriceNotOnTick", units, err)
			}
		default:
			if err != nil {
				t.Fatalf("NewPrice(%d): unexpected error: %v", units, err)
			}
			if price.Units() != units || !price.IsValid() {
				t.Fatalf("NewPrice(%d) returned invalid price", units)
			}
		}
	})
}

func FuzzQuantityBounds(f *testing.F) {
	base, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		f.Fatal(err)
	}
	quote, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		f.Fatal(err)
	}
	const lotSize uint64 = 10_000
	symbol, err := NewSymbol("BTC-USD", base, quote, 1, lotSize)
	if err != nil {
		f.Fatal(err)
	}
	maxQuantity := symbol.MaxQuantity()
	f.Add(int64(0))
	f.Add(int64(-1))
	f.Add(int64(1))
	f.Add(int64(lotSize))
	f.Add(int64(maxQuantity))
	f.Add(int64(maxQuantity - maxQuantity%lotSize))
	f.Add(int64(math.MaxInt64))
	f.Add(int64(math.MinInt64))
	f.Fuzz(func(t *testing.T, units int64) {
		quantity, err := NewQuantity(symbol, units)
		switch {
		case units <= 0:
			if !errors.Is(err, ErrInvalidQuantity) {
				t.Fatalf("NewQuantity(%d): got %v, want ErrInvalidQuantity", units, err)
			}
		case uint64(units) > maxQuantity:
			if !errors.Is(err, ErrInvalidQuantity) {
				t.Fatalf("NewQuantity(%d): got %v, want ErrInvalidQuantity", units, err)
			}
		case uint64(units)%lotSize != 0:
			if !errors.Is(err, ErrQuantityNotOnLot) {
				t.Fatalf("NewQuantity(%d): got %v, want ErrQuantityNotOnLot", units, err)
			}
		default:
			if err != nil {
				t.Fatalf("NewQuantity(%d): unexpected error: %v", units, err)
			}
			if quantity.Units() != units || !quantity.IsValid() {
				t.Fatalf("NewQuantity(%d) returned invalid quantity", units)
			}
		}
	})
}
