package domain

import (
	"errors"
	"math"
	"strings"
)

var (
	ErrEmptySymbolCode     = errors.New("symbol code cannot be empty")
	ErrSymbolCodeTooLong   = errors.New("symbol code exceeds maximum length")
	ErrInvalidSymbolCode   = errors.New("symbol code does not match its assets")
	ErrSameSymbolAssets    = errors.New("base and quote assets must be different")
	ErrInvalidBaseAsset    = errors.New("base asset is invalid")
	ErrInvalidQuoteAsset   = errors.New("quote asset is invalid")
	ErrInvalidTickSize     = errors.New("tick size must be greater than zero")
	ErrInvalidLotSize      = errors.New("lot size must be greater than zero")
	ErrInvalidMinQuantity  = errors.New("minimum quantity must be positive and aligned to lot size")
	ErrInvalidMaxQuantity  = errors.New("maximum quantity must be at least minimum quantity and aligned to lot size")
	ErrInvalidPriceBand    = errors.New("price band must not exceed 100 percent")
	ErrInvalidSymbolStatus = errors.New("symbol status is invalid")
	ErrSymbolNotTrading    = errors.New("symbol is not accepting new orders")
	ErrInexactTickLot      = errors.New("tick size times lot size must give a whole number of quote units")
)

const MaxSymbolCodeLength = 2*MaxAssetCodeLength + 1

type SymbolStatus uint8

const (
	SymbolStatusTrading SymbolStatus = iota + 1
	SymbolStatusHalted
	SymbolStatusDisabled
)

func (s SymbolStatus) IsValid() bool {
	return s == SymbolStatusTrading ||
		s == SymbolStatusHalted ||
		s == SymbolStatusDisabled
}

type SymbolConfig struct {
	MinQuantity  uint64
	MaxQuantity  uint64
	PriceBandBPS uint32
	Status       SymbolStatus
}

type Symbol struct {
	code         string
	baseAsset    Asset
	quoteAsset   Asset
	tickSize     uint64
	lotSize      uint64
	minQuantity  uint64
	maxQuantity  uint64
	priceBandBPS uint32
	status       SymbolStatus
}

func NewSymbol(
	code string,
	baseAsset Asset,
	quoteAsset Asset,
	tickSize uint64,
	lotSize uint64,
) (Symbol, error) {
	if lotSize == 0 || lotSize > math.MaxInt64 {
		return Symbol{}, ErrInvalidLotSize
	}
	maxQuantity := uint64(math.MaxInt64)
	maxQuantity -= maxQuantity % lotSize
	return NewSymbolWithConfig(
		code,
		baseAsset,
		quoteAsset,
		tickSize,
		lotSize,
		SymbolConfig{
			MinQuantity:  lotSize,
			MaxQuantity:  maxQuantity,
			PriceBandBPS: 0,
			Status:       SymbolStatusTrading,
		},
	)
}

func NewSymbolWithConfig(
	code string,
	baseAsset Asset,
	quoteAsset Asset,
	tickSize uint64,
	lotSize uint64,
	config SymbolConfig,
) (Symbol, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return Symbol{}, ErrEmptySymbolCode
	}
	if len(code) > MaxSymbolCodeLength {
		return Symbol{}, ErrSymbolCodeTooLong
	}
	if !baseAsset.IsValid() {
		return Symbol{}, ErrInvalidBaseAsset
	}
	if !quoteAsset.IsValid() {
		return Symbol{}, ErrInvalidQuoteAsset
	}
	if baseAsset.Code() == quoteAsset.Code() {
		return Symbol{}, ErrSameSymbolAssets
	}
	expectedCode := baseAsset.Code() + "-" + quoteAsset.Code()
	if code != expectedCode {
		return Symbol{}, ErrInvalidSymbolCode
	}
	if tickSize == 0 || tickSize > math.MaxInt64 {
		return Symbol{}, ErrInvalidTickSize
	}
	if lotSize == 0 || lotSize > math.MaxInt64 {
		return Symbol{}, ErrInvalidLotSize
	}
	if !exactNotional(tickSize, lotSize, baseAsset.Precision()) {
		return Symbol{}, ErrInexactTickLot
	}
	if config.MinQuantity == 0 ||
		config.MinQuantity > math.MaxInt64 ||
		config.MinQuantity%lotSize != 0 {
		return Symbol{}, ErrInvalidMinQuantity
	}
	if config.MaxQuantity < config.MinQuantity ||
		config.MaxQuantity > math.MaxInt64 ||
		config.MaxQuantity%lotSize != 0 {
		return Symbol{}, ErrInvalidMaxQuantity
	}
	if config.PriceBandBPS > 10_000 {
		return Symbol{}, ErrInvalidPriceBand
	}
	if !config.Status.IsValid() {
		return Symbol{}, ErrInvalidSymbolStatus
	}
	return Symbol{
		code:         code,
		baseAsset:    baseAsset,
		quoteAsset:   quoteAsset,
		tickSize:     tickSize,
		lotSize:      lotSize,
		minQuantity:  config.MinQuantity,
		maxQuantity:  config.MaxQuantity,
		priceBandBPS: config.PriceBandBPS,
		status:       config.Status,
	}, nil
}

func (s Symbol) IsValid() bool {
	if s.code == "" ||
		len(s.code) > MaxSymbolCodeLength ||
		s.tickSize == 0 ||
		s.tickSize > math.MaxInt64 ||
		s.lotSize == 0 ||
		s.lotSize > math.MaxInt64 ||
		s.minQuantity == 0 ||
		s.minQuantity > math.MaxInt64 ||
		s.maxQuantity < s.minQuantity ||
		s.maxQuantity > math.MaxInt64 ||
		s.priceBandBPS > 10_000 ||
		!s.status.IsValid() {
		return false
	}
	if s.minQuantity%s.lotSize != 0 ||
		s.maxQuantity%s.lotSize != 0 {
		return false
	}
	if !s.baseAsset.IsValid() || !s.quoteAsset.IsValid() {
		return false
	}
	if s.baseAsset.Code() == s.quoteAsset.Code() {
		return false
	}
	if !exactNotional(s.tickSize, s.lotSize, s.baseAsset.Precision()) {
		return false
	}
	return s.code == s.baseAsset.Code()+"-"+s.quoteAsset.Code()
}

func exactNotional(tickSize, lotSize uint64, basePrecision uint8) bool {
	scale := uint64(1)
	for range basePrecision {
		scale *= 10
	}
	return (tickSize%scale)*(lotSize%scale)%scale == 0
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

func (s Symbol) MinQuantity() uint64 {
	return s.minQuantity
}

func (s Symbol) MaxQuantity() uint64 {
	return s.maxQuantity
}

func (s Symbol) PriceBandBPS() uint32 {
	return s.priceBandBPS
}

func (s Symbol) Status() SymbolStatus {
	return s.status
}

func (s Symbol) IsTrading() bool {
	return s.status == SymbolStatusTrading
}

func (s Symbol) ValidateQuantity(quantity uint64) error {
	if err := s.ValidateExecutionQuantity(quantity); err != nil {
		return err
	}
	if quantity < s.minQuantity {
		return ErrQuantityBelowMinimum
	}
	return nil
}

func (s Symbol) ValidateExecutionQuantity(quantity uint64) error {
	if !s.IsValid() {
		return ErrInvalidQuantitySymbol
	}
	if quantity == 0 {
		return ErrInvalidQuantity
	}
	if quantity > math.MaxInt64 || quantity > s.maxQuantity {
		return ErrQuantityAboveMaximum
	}
	if quantity%s.lotSize != 0 {
		return ErrQuantityNotOnLot
	}
	return nil
}
