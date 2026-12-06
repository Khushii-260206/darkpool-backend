package domain

import "errors"

var (
	ErrInvalidQuantitySymbol = errors.New("quantity symbol is invalid")
	ErrInvalidQuantity       = errors.New("quantity must be greater than zero")
	ErrQuantityNotOnLot      = errors.New("quantity does not match symbol lot size")
)

type Quantity struct {
	symbol Symbol
	units  int64
}

func NewQuantity(symbol Symbol, units int64) (Quantity, error) {
	if _, err := NewSymbol(
		symbol.Code(),
		symbol.BaseAsset(),
		symbol.QuoteAsset(),
		symbol.TickSize(),
		symbol.LotSize(),
	); err != nil {
		return Quantity{}, ErrInvalidQuantitySymbol
	}
	if units <= 0 {
		return Quantity{}, ErrInvalidQuantity
	}
	if uint64(units)%symbol.LotSize() != 0 {
		return Quantity{}, ErrQuantityNotOnLot
	}

	return Quantity{
		symbol: symbol,
		units:  units,
	}, nil
}

func (q Quantity) Symbol() Symbol {
	return q.symbol
}

func (q Quantity) Units() int64 {
	return q.units
}
