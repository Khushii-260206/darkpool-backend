package domain

import (
	"errors"
	"strings"
)

var (
	ErrEmptySymbolCode   = errors.New("symbol code cannot be empty")
	ErrInvalidSymbolCode = errors.New("symbol code does not match its assets")
	ErrSameSymbolAssets  = errors.New("base and quote assets must be different")
	ErrInvalidBaseAsset  = errors.New("base asset is invalid")
	ErrInvalidQuoteAsset = errors.New("quote asset is invalid")
	ErrInvalidTickSize   = errors.New("tick size must be greater than zero")
	ErrInvalidLotSize    = errors.New("lot size must be greater than zero")
)

type Symbol struct {
	code       string
	baseAsset  Asset
	quoteAsset Asset
	// Minimum permitted price increment, in quote-asset smallest units
	// per one whole base asset.
	tickSize uint64
	// Minimum permitted order quantity increment, in base-asset smallest units.
	lotSize uint64
}

func NewSymbol(
	code string,
	baseAsset Asset,
	quoteAsset Asset,
	tickSize uint64,
	lotSize uint64,
) (Symbol, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return Symbol{}, ErrEmptySymbolCode
	}
	if _, err := NewAsset(
		baseAsset.Code(),
		baseAsset.Name(),
		baseAsset.Precision(),
	); err != nil {
		return Symbol{}, ErrInvalidBaseAsset
	}
	if _, err := NewAsset(
		quoteAsset.Code(),
		quoteAsset.Name(),
		quoteAsset.Precision(),
	); err != nil {
		return Symbol{}, ErrInvalidQuoteAsset
	}

	if baseAsset.Code() == quoteAsset.Code() {
		return Symbol{}, ErrSameSymbolAssets
	}

	expectedCode := baseAsset.Code() + "-" + quoteAsset.Code()
	if code != expectedCode {
		return Symbol{}, ErrInvalidSymbolCode
	}
	if tickSize == 0 {
		return Symbol{}, ErrInvalidTickSize
	}
	if lotSize == 0 {
		return Symbol{}, ErrInvalidLotSize
	}
	return Symbol{
		code:       code,
		baseAsset:  baseAsset,
		quoteAsset: quoteAsset,
		tickSize:   tickSize,
		lotSize:    lotSize,
	}, nil
}

func (s Symbol) Code() string {
	return s.code
}

func (s Symbol) BaseAsset() Asset {
	return s.baseAsset
}

func (s Symbol) QuoteAsset() Asset {
	return s.quoteAsset
}

func (s Symbol) TickSize() uint64 {
	return s.tickSize
}

func (s Symbol) LotSize() uint64 {
	return s.lotSize
}
