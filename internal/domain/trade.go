package domain

import (
	"errors"
	"fmt"
	"time"
)

type TradeID int64

func (id TradeID) IsValid() bool {
	return id > 0
}

func (id TradeID) String() string {
	return fmt.Sprintf("%d", id)
}

type Trade struct {
	id             TradeID
	symbol         Symbol
	makerOrderID   OrderID
	makerAccountID AccountID
	takerOrderID   OrderID
	takerAccountID AccountID
	takerSide      OrderSide
	price          Price
	quantity       Quantity
	takerFee       int64
	makerFee       int64
	sequence       int64
	tradeIndex     int64
	executedAt     time.Time
}

var (
	ErrInvalidTradeID              = errors.New("trade ID is invalid")
	ErrInvalidTradeSymbol          = errors.New("trade symbol is invalid")
	ErrInvalidTradeMakerOrder      = errors.New("trade maker order ID is invalid")
	ErrInvalidTradeTakerOrder      = errors.New("trade taker order ID is invalid")
	ErrSameTradeOrders             = errors.New("trade maker and taker orders must be different")
	ErrInvalidTradeMakerAccount    = errors.New("trade maker account ID is invalid")
	ErrInvalidTradeTakerAccount    = errors.New("trade taker account ID is invalid")
	ErrSameTradeAccounts           = errors.New("trade maker and taker accounts must be different")
	ErrInvalidTradeSide            = errors.New("trade taker side is invalid")
	ErrInvalidTradePrice           = errors.New("trade price is invalid")
	ErrTradePriceSymbolMismatch    = errors.New("trade price symbol does not match trade symbol")
	ErrInvalidTradeQuantity        = errors.New("trade quantity is invalid")
	ErrTradeQuantitySymbolMismatch = errors.New("trade quantity symbol does not match trade symbol")
	ErrInvalidTradeSequence        = errors.New("trade sequence is invalid")
	ErrInvalidTradeIndex           = errors.New("trade index is invalid")
	ErrInvalidTradeFee             = errors.New("trade fee is invalid")
	ErrInvalidTradeTimestamp       = errors.New("trade timestamp is invalid")
)

func NewTrade(
	id TradeID,
	symbol Symbol,
	makerOrderID OrderID,
	makerAccountID AccountID,
	takerOrderID OrderID,
	takerAccountID AccountID,
	takerSide OrderSide,
	price Price,
	quantity Quantity,
	takerFee int64,
	makerFee int64,
	sequence int64,
	tradeIndex int64,
	executedAt time.Time,
) (Trade, error) {
	if !id.IsValid() {
		return Trade{}, ErrInvalidTradeID
	}
	if !symbol.IsValid() {
		return Trade{}, ErrInvalidTradeSymbol
	}
	if !makerOrderID.IsValid() {
		return Trade{}, ErrInvalidTradeMakerOrder
	}
	if !takerOrderID.IsValid() {
		return Trade{}, ErrInvalidTradeTakerOrder
	}
	if makerOrderID == takerOrderID {
		return Trade{}, ErrSameTradeOrders
	}
	if !makerAccountID.IsValid() {
		return Trade{}, ErrInvalidTradeMakerAccount
	}
	if !takerAccountID.IsValid() {
		return Trade{}, ErrInvalidTradeTakerAccount
	}
	if makerAccountID == takerAccountID {
		return Trade{}, ErrSameTradeAccounts
	}
	if !takerSide.IsValid() {
		return Trade{}, ErrInvalidTradeSide
	}
	validPrice, err := NewPrice(price.Symbol(), price.Units())
	if err != nil {
		return Trade{}, ErrInvalidTradePrice
	}
	if validPrice.Symbol() != symbol {
		return Trade{}, ErrTradePriceSymbolMismatch
	}
	validQuantity, err := NewQuantity(quantity.Symbol(), quantity.Units())
	if err != nil {
		return Trade{}, ErrInvalidTradeQuantity
	}
	if validQuantity.Symbol() != symbol {
		return Trade{}, ErrTradeQuantitySymbolMismatch
	}
	if sequence <= 0 {
		return Trade{}, ErrInvalidTradeSequence
	}
	if tradeIndex < 0 {
		return Trade{}, ErrInvalidTradeIndex
	}
	if takerFee < 0 || makerFee < 0 {
		return Trade{}, ErrInvalidTradeFee
	}
	if executedAt.IsZero() {
		return Trade{}, ErrInvalidTradeTimestamp
	}
	return Trade{
		id:             id,
		symbol:         symbol,
		makerOrderID:   makerOrderID,
		makerAccountID: makerAccountID,
		takerOrderID:   takerOrderID,
		takerAccountID: takerAccountID,
		takerSide:      takerSide,
		price:          validPrice,
		quantity:       validQuantity,
		takerFee:       takerFee,
		makerFee:       makerFee,
		sequence:       sequence,
		tradeIndex:     tradeIndex,
		executedAt:     executedAt.UTC(),
	}, nil
}

func (t Trade) ID() TradeID {
	return t.id
}

func (t Trade) Symbol() Symbol {
	return t.symbol
}

func (t Trade) MakerOrderID() OrderID {
	return t.makerOrderID
}

func (t Trade) MakerAccountID() AccountID {
	return t.makerAccountID
}

func (t Trade) TakerOrderID() OrderID {
	return t.takerOrderID
}

func (t Trade) TakerAccountID() AccountID {
	return t.takerAccountID
}

func (t Trade) TakerSide() OrderSide {
	return t.takerSide
}

func (t Trade) Price() Price {
	return t.price
}

func (t Trade) Quantity() Quantity {
	return t.quantity
}

func (t Trade) TakerFee() int64 {
	return t.takerFee
}

func (t Trade) MakerFee() int64 {
	return t.makerFee
}

func (t Trade) Sequence() int64 {
	return t.sequence
}

func (t Trade) TradeIndex() int64 {
	return t.tradeIndex
}

func (t Trade) ExecutedAt() time.Time {
	return t.executedAt
}
