package domain

import (
	"errors"
	"math"
	"testing"
)

func TestSymbolRejectsInexactTickAndLot(t *testing.T) {
	quote, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		precision uint8
		tick      uint64
		lot       uint64
		want      error
	}{
		{"fractional quote unit", 8, 1000, 100, ErrInexactTickLot},
		{"exactly one quote unit", 8, 1_000_000, 100, nil},
		{"whole base unit lot", 8, 1, 100_000_000, nil},
		{"no precision", 0, 1, 1, nil},
		{"large values stay exact", 8, math.MaxInt64 - math.MaxInt64%100_000_000, math.MaxInt64 - 6, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base, err := NewAsset("BTC", "Bitcoin", tc.precision)
			if err != nil {
				t.Fatal(err)
			}
			_, err = NewSymbol("BTC-USDT", base, quote, tc.tick, tc.lot)
			if !errors.Is(err, tc.want) {
				t.Fatalf("NewSymbol() error = %v, want %v", err, tc.want)
			}
		})
	}
}
