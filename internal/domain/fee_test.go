package domain

import (
	"errors"
	"math"
	"testing"
)

func TestFeeRoundsDown(t *testing.T) {
	usd, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		notional, bps, want int64
	}{
		{10_000, 0, 0},
		{10_000, 25, 25},
		{399, 25, 0},
		{400, 25, 1},
		{799, 25, 1},
		{math.MaxInt64, MaxFeeBPS, math.MaxInt64},
		{math.MaxInt64, 1, math.MaxInt64 / 10_000},
	}
	for _, tt := range tests {
		notional, err := NewAmount(usd, tt.notional)
		if err != nil {
			t.Fatal(err)
		}
		fee, err := Fee(notional, tt.bps)
		if err != nil || fee.Units() != tt.want || fee.Asset() != usd {
			t.Errorf("Fee(%d, %d) = %d, %v, want %d", tt.notional, tt.bps, fee.Units(), err, tt.want)
		}
	}
	notional, _ := NewAmount(usd, 1)
	for _, bps := range []int64{-1, MaxFeeBPS + 1} {
		if _, err := Fee(notional, bps); !errors.Is(err, ErrInvalidFeeRate) {
			t.Errorf("Fee(%d) error = %v", bps, err)
		}
	}
	if _, err := Fee(Amount{}, 1); !errors.Is(err, ErrInvalidAmountAsset) {
		t.Errorf("zero amount error = %v", err)
	}
}
