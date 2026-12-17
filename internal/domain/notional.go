package domain

import (
	"errors"
	"math/big"
)

var (
	ErrNotionalSymbolMismatch = errors.New("price and quantity symbols do not match")
	ErrInexactNotional        = errors.New("notional is not a whole number of quote units")
	ErrNotionalOverflow       = errors.New("notional exceeds the supported integer range")
)

// QuoteNotional returns the trade notional in the quote asset's smallest units:
//
//	price_units * qty_units / 10^base_precision
//
// See ADR-0002 section 2. The product is computed with a wide intermediate.
// The result is never rounded: an inexact division returns ErrInexactNotional
// and a result above math.MaxInt64 returns ErrNotionalOverflow.
func QuoteNotional(price Price, quantity Quantity) (Amount, error) {
	if !price.IsValid() {
		return Amount{}, ErrInvalidPrice
	}
	if !quantity.IsValid() {
		return Amount{}, ErrInvalidQuantity
	}
	if price.Symbol() != quantity.Symbol() {
		return Amount{}, ErrNotionalSymbolMismatch
	}
	symbol := price.Symbol()

	product := new(big.Int).Mul(
		big.NewInt(price.Units()),
		big.NewInt(quantity.Units()),
	)
	scale := new(big.Int).Exp(
		big.NewInt(10),
		big.NewInt(int64(symbol.BaseAsset().Precision())),
		nil,
	)
	notional, remainder := new(big.Int).QuoRem(product, scale, new(big.Int))
	if remainder.Sign() != 0 {
		return Amount{}, ErrInexactNotional
	}
	if !notional.IsInt64() {
		return Amount{}, ErrNotionalOverflow
	}
	return NewAmount(symbol.QuoteAsset(), notional.Int64())
}
