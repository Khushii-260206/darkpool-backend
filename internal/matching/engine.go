package matching

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrNilOrder            = errors.New("incoming order is nil")
	ErrInvalidOrderStatus  = errors.New("incoming order must be NEW")
	ErrOrderSymbolMismatch = errors.New("incoming order symbol does not match order book")
	ErrInvalidOrderSide    = errors.New("incoming order side is invalid")
	ErrInvalidOrderType    = errors.New("incoming order type is invalid")
	ErrInvalidOrderPrice   = errors.New("limit order price is missing")
	ErrInvalidMakerOrder   = errors.New("resting order is invalid")
)

type Engine struct {
	book *orderbook.OrderBook
}

func NewEngine(book *orderbook.OrderBook) (*Engine, error) {
	if book == nil {
		return nil, errors.New("order book is nil")
	}
	return &Engine{book: book}, nil
}

func (e *Engine) Process(incoming *domain.Order) ([]domain.Trade, error) {
	if incoming == nil {
		return nil, ErrNilOrder
	}
	if err := e.book.ValidateIncomingOrder(incoming); err != nil {
		return nil, fmt.Errorf("validate incoming order: %w", err)
	}
	if incoming.Status() != domain.OrderStatusNew {
		return nil, ErrInvalidOrderStatus
	}
	if incoming.Symbol() != e.book.Symbol() {
		return nil, ErrOrderSymbolMismatch
	}
	if !incoming.Side().IsValid() {
		return nil, ErrInvalidOrderSide
	}
	if !incoming.Type().IsValid() {
		return nil, ErrInvalidOrderType
	}
	if incoming.Type() == domain.OrderTypeLimit {
		price, exists := incoming.Price()
		if !exists || price.Symbol() != incoming.Symbol() {
			return nil, ErrInvalidOrderPrice
		}
	}
	if err := incoming.Open(); err != nil {
		return nil, fmt.Errorf("open incoming order: %w", err)
	}
	trades := make([]domain.Trade, 0)
	for incoming.RemainingQuantity() > 0 {
		maker, exists := e.book.BestOpposingOrder(incoming.Side())
		if !exists {
			break
		}
		if maker == nil {
			return trades, ErrInvalidMakerOrder
		}
		if maker.Status() != domain.OrderStatusOpen &&
			maker.Status() != domain.OrderStatusPartiallyFilled {
			return trades, ErrInvalidMakerOrder
		}
		makerPrice, hasMakerPrice := maker.Price()
		if !hasMakerPrice {
			return trades, ErrInvalidMakerOrder
		}
		if !e.crosses(incoming, makerPrice) {
			break
		}
		if maker.AccountID() == incoming.AccountID() {
			if err := incoming.Cancel(); err != nil {
				return trades, fmt.Errorf("cancel self-trading order: %w", err)
			}
			return trades, nil
		}
		if maker.RemainingQuantity() <= 0 {
			return trades, ErrInvalidMakerOrder
		}
		fillUnits := incoming.RemainingQuantity()
		if maker.RemainingQuantity() < fillUnits {
			fillUnits = maker.RemainingQuantity()
		}
		fillQuantity, err := domain.NewQuantity(incoming.Symbol(), fillUnits)
		if err != nil {
			return trades, fmt.Errorf("create fill quantity: %w", err)
		}
		trade, err := domain.NewTrade(incoming.Symbol(), maker.ID(), maker.AccountID(), incoming.ID(), incoming.AccountID(), makerPrice, fillQuantity)
		if err != nil {
			return trades, fmt.Errorf("create trade: %w", err)
		}
		if err := maker.ValidateFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("validate maker fill: %w", err)
		}
		if err := incoming.ValidateFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("validate incoming fill: %w", err)
		}
		if err := maker.ApplyFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("fill maker order: %w", err)
		}
		if err := incoming.ApplyFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("fill incoming order: %w", err)
		}
		trades = append(trades, trade)
		if maker.Status() == domain.OrderStatusFilled {
			if err := e.book.RemoveFilledOrder(maker.ID()); err != nil {
				return trades, fmt.Errorf("remove filled maker order: %w", err)
			}
		}
	}
	if incoming.Status() == domain.OrderStatusFilled {
		return trades, nil
	}
	if incoming.Type() == domain.OrderTypeMarket {
		if err := incoming.Cancel(); err != nil {
			return trades, fmt.Errorf("cancel unfilled market order: %w", err)
		}
		return trades, nil
	}
	if err := e.book.AddOrder(incoming); err != nil {
		return trades, fmt.Errorf("add remaining limit order to book: %w", err)
	}
	return trades, nil
}

func (e *Engine) crosses(
	incoming *domain.Order,
	bestOpposingPrice domain.Price,
) bool {
	if incoming.Type() == domain.OrderTypeMarket {
		return true
	}
	limitPrice, exists := incoming.Price()
	if !exists {
		return false
	}
	switch incoming.Side() {
	case domain.OrderSideBuy:
		return limitPrice.Units() >= bestOpposingPrice.Units()
	case domain.OrderSideSell:
		return limitPrice.Units() <= bestOpposingPrice.Units()
	default:
		return false
	}
}
