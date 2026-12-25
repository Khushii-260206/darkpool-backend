package domain

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidQuantitySymbol = errors.New("quantity symbol is invalid")
	ErrInvalidQuantity       = errors.New("quantity must be greater than zero and within symbol limits")
	ErrQuantityNotOnLot      = errors.New("quantity does not match symbol lot size")
	ErrQuantityBelowMinimum  = fmt.Errorf("%w: below symbol minimum", ErrInvalidQuantity)
	ErrQuantityAboveMaximum  = fmt.Errorf("%w: above symbol maximum", ErrInvalidQuantity)
)

type Quantity struct {
	symbol Symbol
	units  int64
}

func NewQuantity(symbol Symbol, units int64) (Quantity, error) {
	if !symbol.IsValid() {
		return Quantity{}, ErrInvalidQuantitySymbol
	}
	if units <= 0 {
		return Quantity{}, ErrInvalidQuantity
	}
	if err := symbol.ValidateExecutionQuantity(uint64(units)); err != nil {
		return Quantity{}, err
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

func (q Quantity) IsValid() bool {
	_, err := NewQuantity(q.symbol, q.units)
	return err == nil
}
