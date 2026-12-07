package orderbook

import (
	"errors"
	"fmt"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidOrderSide           = errors.New("order side is invalid")
	ErrInvalidOrderType           = errors.New("order type is invalid")
	ErrOrderNotFound              = errors.New("order not found in order book")
	ErrOrderNotFilled             = errors.New("order is not fully filled")
	ErrInvalidIncomingOrderStatus = errors.New("incoming order must be NEW")
)

type OrderBook struct {
	symbol    domain.Symbol
	bids      []*PriceLevel
	asks      []*PriceLevel
	bidLevels map[int64]*PriceLevel
	askLevels map[int64]*PriceLevel
	orders    map[domain.OrderID]*domain.Order
}

type OrderSnapshot struct {
	ID                domain.OrderID
	AccountID         domain.AccountID
	Symbol            domain.Symbol
	Side              domain.OrderSide
	Type              domain.OrderType
	Price             domain.Price
	HasPrice          bool
	Quantity          domain.Quantity
	FilledUnits       int64
	RemainingQuantity int64
	Status            domain.OrderStatus
	CreatedAt         time.Time
}

func NewOrderBook(symbol domain.Symbol) (*OrderBook, error) {
	validSymbol, err := domain.NewSymbol(
		symbol.Code(),
		symbol.BaseAsset(),
		symbol.QuoteAsset(),
		symbol.TickSize(),
		symbol.LotSize(),
	)
	if err != nil {
		return nil, fmt.Errorf("invalid order book symbol: %w", err)
	}

	return &OrderBook{
		symbol:    validSymbol,
		bids:      make([]*PriceLevel, 0),
		asks:      make([]*PriceLevel, 0),
		bidLevels: make(map[int64]*PriceLevel),
		askLevels: make(map[int64]*PriceLevel),
		orders:    make(map[domain.OrderID]*domain.Order),
	}, nil
}

func (o *OrderBook) Symbol() domain.Symbol {
	return o.symbol
}

func (o *OrderBook) GetOrderSnapshot(id domain.OrderID) (OrderSnapshot, bool) {
	order, exists := o.orders[id]
	if !exists {
		return OrderSnapshot{}, false
	}
	price, hasPrice := order.Price()
	return OrderSnapshot{
		ID:                order.ID(),
		AccountID:         order.AccountID(),
		Symbol:            order.Symbol(),
		Side:              order.Side(),
		Type:              order.Type(),
		Price:             price,
		HasPrice:          hasPrice,
		Quantity:          order.Quantity(),
		FilledUnits:       order.FilledUnits(),
		RemainingQuantity: order.RemainingQuantity(),
		Status:            order.Status(),
		CreatedAt:         order.CreatedAt(),
	}, true
}

func (o *OrderBook) CancelOrder(id domain.OrderID) error {
	order, exists := o.orders[id]
	if !exists {
		return ErrOrderNotFound
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	var level *PriceLevel
	switch order.Side() {
	case domain.OrderSideBuy:
		level = o.bidLevels[price.Units()]
	case domain.OrderSideSell:
		level = o.askLevels[price.Units()]
	default:
		return ErrInvalidOrderSide
	}
	if level == nil {
		return ErrOrderNotFound
	}
	if order.Status() != domain.OrderStatusOpen &&
		order.Status() != domain.OrderStatusPartiallyFilled {
		return ErrInvalidRestingStatus
	}
	removed, found := level.RemoveOrder(id)
	if !found || removed != order {
		return ErrOrderNotFound
	}
	if err := order.Cancel(); err != nil {
		return err
	}
	delete(o.orders, id)
	if level.IsEmpty() {
		if order.Side() == domain.OrderSideBuy {
			o.removeBidLevel(price.Units())
		} else {
			o.removeAskLevel(price.Units())
		}
	}
	return nil
}

func (o *OrderBook) RemoveFilledOrder(id domain.OrderID) error {
	order, exists := o.orders[id]
	if !exists {
		return ErrOrderNotFound
	}
	if order.Status() != domain.OrderStatusFilled {
		return ErrOrderNotFilled
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	var level *PriceLevel
	switch order.Side() {
	case domain.OrderSideBuy:
		level = o.bidLevels[price.Units()]
	case domain.OrderSideSell:
		level = o.askLevels[price.Units()]
	default:
		return ErrInvalidOrderSide
	}
	if level == nil {
		return ErrOrderNotFound
	}
	removed, found := level.RemoveOrder(id)
	if !found || removed != order {
		return ErrOrderNotFound
	}
	delete(o.orders, id)
	if level.IsEmpty() {
		if order.Side() == domain.OrderSideBuy {
			o.removeBidLevel(price.Units())
		} else {
			o.removeAskLevel(price.Units())
		}
	}
	return nil
}

func (o *OrderBook) BestBid() (domain.Price, bool) {
	if len(o.bids) == 0 {
		return domain.Price{}, false
	}
	return o.bids[0].Price(), true
}

func (o *OrderBook) BestAsk() (domain.Price, bool) {
	if len(o.asks) == 0 {
		return domain.Price{}, false
	}
	return o.asks[0].Price(), true
}

func (o *OrderBook) ValidateIncomingOrder(order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
	}
	if _, exists := o.orders[order.ID()]; exists {
		return ErrDuplicateOrder
	}
	if order.Symbol() != o.symbol {
		return ErrOrderSymbolMismatch
	}
	if !order.Side().IsValid() {
		return ErrInvalidOrderSide
	}
	if !order.Type().IsValid() {
		return ErrInvalidOrderType
	}
	if order.Status() != domain.OrderStatusNew {
		return ErrInvalidIncomingOrderStatus
	}
	quantity, err := domain.NewQuantity(
		order.Quantity().Symbol(),
		order.Quantity().Units(),
	)
	if err != nil {
		return err
	}
	if quantity.Symbol() != o.symbol {
		return ErrOrderSymbolMismatch
	}
	switch order.Type() {
	case domain.OrderTypeLimit:
		price, exists := order.Price()
		if !exists {
			return ErrInvalidOrderType
		}
		validPrice, err := domain.NewPrice(
			price.Symbol(),
			price.Units(),
		)
		if err != nil {
			return err
		}
		if validPrice.Symbol() != o.symbol {
			return ErrOrderSymbolMismatch
		}
	case domain.OrderTypeMarket:
		if _, exists := order.Price(); exists {
			return ErrInvalidOrderType
		}
	}
	return nil
}

func (o *OrderBook) AddOrder(order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
	}
	if _, exists := o.orders[order.ID()]; exists {
		return ErrDuplicateOrder
	}
	if order.Symbol() != o.symbol {
		return ErrOrderSymbolMismatch
	}
	if order.Side() != domain.OrderSideBuy &&
		order.Side() != domain.OrderSideSell {
		return ErrInvalidOrderSide
	}
	if order.Type() != domain.OrderTypeLimit {
		return ErrInvalidOrderType
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	if order.Status() != domain.OrderStatusOpen &&
		order.Status() != domain.OrderStatusPartiallyFilled {
		return ErrInvalidRestingStatus
	}
	if order.Side() == domain.OrderSideBuy {
		return o.addBid(order, price)
	}
	return o.addAsk(order, price)
}

func (o *OrderBook) removeBidLevel(priceUnits int64) {
	for i, level := range o.bids {
		if level.Price().Units() == priceUnits {
			o.bids = append(o.bids[:i], o.bids[i+1:]...)
			delete(o.bidLevels, priceUnits)
			return
		}
	}
}

func (o *OrderBook) addBid(
	order *domain.Order,
	price domain.Price,
) error {
	priceUnits := price.Units()
	if level, exists := o.bidLevels[priceUnits]; exists {
		if err := level.AddOrder(order); err != nil {
			return err
		}
		o.orders[order.ID()] = order
		return nil
	}
	level, err := NewPriceLevel(price)
	if err != nil {
		return err
	}
	if err := level.AddOrder(order); err != nil {
		return err
	}
	insertAt := len(o.bids)
	for i, existing := range o.bids {
		if priceUnits > existing.Price().Units() {
			insertAt = i
			break
		}
	}
	o.bids = append(o.bids, nil)
	copy(o.bids[insertAt+1:], o.bids[insertAt:])
	o.bids[insertAt] = level
	o.bidLevels[priceUnits] = level
	o.orders[order.ID()] = order
	return nil
}

func (o *OrderBook) removeAskLevel(priceUnits int64) {
	for i, level := range o.asks {
		if level.Price().Units() == priceUnits {
			o.asks = append(o.asks[:i], o.asks[i+1:]...)
			delete(o.askLevels, priceUnits)
			return
		}
	}
}

func (o *OrderBook) addAsk(
	order *domain.Order,
	price domain.Price,
) error {
	priceUnits := price.Units()
	if level, exists := o.askLevels[priceUnits]; exists {
		if err := level.AddOrder(order); err != nil {
			return err
		}

		o.orders[order.ID()] = order
		return nil
	}
	level, err := NewPriceLevel(price)
	if err != nil {
		return err
	}
	if err := level.AddOrder(order); err != nil {
		return err
	}
	insertAt := len(o.asks)
	for i, existing := range o.asks {
		if priceUnits < existing.Price().Units() {
			insertAt = i
			break
		}
	}
	o.asks = append(o.asks, nil)
	copy(o.asks[insertAt+1:], o.asks[insertAt:])
	o.asks[insertAt] = level
	o.askLevels[priceUnits] = level
	o.orders[order.ID()] = order
	return nil
}

func (b *OrderBook) BestOpposingOrder(
	side domain.OrderSide,
) (*domain.Order, bool) {
	switch side {
	case domain.OrderSideBuy:
		if len(b.asks) == 0 {
			return nil, false
		}
		return b.asks[0].FirstOrder()
	case domain.OrderSideSell:
		if len(b.bids) == 0 {
			return nil, false
		}
		return b.bids[0].FirstOrder()
	default:
		return nil, false
	}
}
