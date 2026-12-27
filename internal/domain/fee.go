package domain

import (
	"errors"
	"math/bits"
)

const MaxFeeBPS = 10_000

var ErrInvalidFeeRate = errors.New("fee rate must be between 0 and 100 percent")

func Fee(notional Amount, bps int64) (Amount, error) {
	if !notional.IsValid() {
		return Amount{}, ErrInvalidAmountAsset
	}
	if bps < 0 || bps > MaxFeeBPS {
		return Amount{}, ErrInvalidFeeRate
	}
	high, low := bits.Mul64(uint64(notional.Units()), uint64(bps))
	fee, _ := bits.Div64(high, low, MaxFeeBPS)
	return NewAmount(notional.Asset(), int64(fee))
}
