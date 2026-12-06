package domain

import "errors"

var (
	ErrInvalidPriceSymbol = errors.New("price symbol is invalid")
	ErrInvalidPrice       = errors.New("price must be greater than zero")
	ErrPriceNotOnTick     = errors.New("price does not match symbol tick size")
)

type Price struct {
	symbol Symbol
	units  int64
}

func NewPrice(symbol Symbol, units int64) (Price, error) {
	if _, err := NewSymbol(
		symbol.Code(),
		symbol.BaseAsset(),
		symbol.QuoteAsset(),
		symbol.TickSize(),
		symbol.LotSize(),
	); err != nil {
		return Price{}, ErrInvalidPriceSymbol
	}
	if units <= 0 {
		return Price{}, ErrInvalidPrice
	}
	if uint64(units)%symbol.TickSize() != 0 {
		return Price{}, ErrPriceNotOnTick
	}
	return Price{
		symbol: symbol,
		units:  units,
	}, nil
}

func (p Price) Symbol() Symbol {
	return p.symbol
}

func (p Price) Units() int64 {
	return p.units
}
