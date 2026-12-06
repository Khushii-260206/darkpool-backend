package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type TradeID [16]byte

func NewTradeID() (TradeID, error) {
	var id TradeID
	if _, err := rand.Read(id[:]); err != nil {
		return TradeID{}, fmt.Errorf("generate trade ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id, nil
}

func (id TradeID) String() string {
	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		id[0:4],
		id[4:6],
		id[6:8],
		id[8:10],
		id[10:16],
	)
}

type Trade struct {
	id             TradeID
	symbol         Symbol
	makerOrderID   OrderID
	makerAccountID AccountID
	takerOrderID   OrderID
	takerAccountID AccountID
	price          Price
	quantity       Quantity
	executedAt     time.Time
}

var (
	ErrInvalidTradeSymbol          = errors.New("trade symbol is invalid")
	ErrInvalidTradeMakerOrder      = errors.New("trade maker order ID is invalid")
	ErrInvalidTradeTakerOrder      = errors.New("trade taker order ID is invalid")
	ErrSameTradeOrders             = errors.New("trade maker and taker orders must be different")
	ErrInvalidTradeMakerAccount    = errors.New("trade maker account ID is invalid")
	ErrInvalidTradeTakerAccount    = errors.New("trade taker account ID is invalid")
	ErrSameTradeAccounts           = errors.New("trade maker and taker accounts must be different")
	ErrInvalidTradePrice           = errors.New("trade price is invalid")
	ErrTradePriceSymbolMismatch    = errors.New("trade price symbol does not match trade symbol")
	ErrInvalidTradeQuantity        = errors.New("trade quantity is invalid")
	ErrTradeQuantitySymbolMismatch = errors.New("trade quantity symbol does not match trade symbol")
)

func NewTrade(
	symbol Symbol,
	makerOrderID OrderID,
	makerAccountID AccountID,
	takerOrderID OrderID,
	takerAccountID AccountID,
	price Price,
	quantity Quantity,
) (Trade, error) {
	validSymbol, err := NewSymbol(
		symbol.Code(),
		symbol.BaseAsset(),
		symbol.QuoteAsset(),
		symbol.TickSize(),
		symbol.LotSize(),
	)
	if err != nil {
		return Trade{}, ErrInvalidTradeSymbol
	}
	if makerOrderID == (OrderID{}) {
		return Trade{}, ErrInvalidTradeMakerOrder
	}
	if takerOrderID == (OrderID{}) {
		return Trade{}, ErrInvalidTradeTakerOrder
	}
	if makerOrderID == takerOrderID {
		return Trade{}, ErrSameTradeOrders
	}
	if makerAccountID == (AccountID{}) {
		return Trade{}, ErrInvalidTradeMakerAccount
	}
	if takerAccountID == (AccountID{}) {
		return Trade{}, ErrInvalidTradeTakerAccount
	}
	if makerAccountID == takerAccountID {
		return Trade{}, ErrSameTradeAccounts
	}
	validPrice, err := NewPrice(price.Symbol(), price.Units())
	if err != nil {
		return Trade{}, ErrInvalidTradePrice
	}
	if validPrice.Symbol() != validSymbol {
		return Trade{}, ErrTradePriceSymbolMismatch
	}
	validQuantity, err := NewQuantity(quantity.Symbol(), quantity.Units())
	if err != nil {
		return Trade{}, ErrInvalidTradeQuantity
	}
	if validQuantity.Symbol() != validSymbol {
		return Trade{}, ErrTradeQuantitySymbolMismatch
	}
	id, err := NewTradeID()
	if err != nil {
		return Trade{}, fmt.Errorf("create trade ID: %w", err)
	}
	return Trade{
		id:             id,
		symbol:         validSymbol,
		makerOrderID:   makerOrderID,
		makerAccountID: makerAccountID,
		takerOrderID:   takerOrderID,
		takerAccountID: takerAccountID,
		price:          validPrice,
		quantity:       validQuantity,
		executedAt:     time.Now().UTC(),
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

func (t Trade) Price() Price {
	return t.price
}

func (t Trade) Quantity() Quantity {
	return t.quantity
}

func (t Trade) ExecutedAt() time.Time {
	return t.executedAt
}
