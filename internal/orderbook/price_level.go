package orderbook

import (
	"container/list"
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrNilOrder               = errors.New("order is nil")
	ErrInvalidPriceLevel      = errors.New("price level is invalid")
	ErrInvalidRestingOrder    = errors.New("only limit orders can rest in the order book")
	ErrOrderPriceMismatch     = errors.New("order price does not match price level")
	ErrOrderSymbolMismatch    = errors.New("order symbol does not match price level")
	ErrInvalidRestingStatus   = errors.New("order must be open or partially filled")
	ErrDuplicateOrder         = errors.New("order already exists in price level")
	ErrInvalidRestingQty      = errors.New("resting order must have positive remaining quantity")
	ErrInvalidRestingID       = errors.New("resting order has invalid ID")
	ErrCorruptPriceLevelOrder = errors.New("invalid order stored in price level")
)

type PriceLevel struct {
	price  domain.Price
	orders *list.List
	index  map[domain.OrderID]*list.Element
}

func NewPriceLevel(price domain.Price) (*PriceLevel, error) {
	validPrice, err := domain.NewPrice(
		price.Symbol(),
		price.Units(),
	)
	if err != nil {
		return nil, fmt.Errorf("invalid price level price: %w", err)
	}
	return &PriceLevel{
		price:  validPrice,
		orders: list.New(),
		index:  make(map[domain.OrderID]*list.Element),
	}, nil
}

func (p *PriceLevel) Price() domain.Price {
	if p == nil {
		return domain.Price{}
	}
	return p.price
}

func (p *PriceLevel) OrderCount() int {
	if p == nil || p.orders == nil {
		return 0
	}
	return p.orders.Len()
}

func (p *PriceLevel) IsEmpty() bool {
	return p.OrderCount() == 0
}

func (p *PriceLevel) addOrder(order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
	}
	if p == nil || p.orders == nil || !p.price.IsValid() {
		return ErrInvalidPriceLevel
	}
	if !order.ID().IsValid() {
		return ErrInvalidRestingID
	}
	if order.Type() != domain.OrderTypeLimit {
		return ErrInvalidRestingOrder
	}
	orderPrice, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidRestingOrder
	}
	if order.Symbol() != p.price.Symbol() {
		return ErrOrderSymbolMismatch
	}
	if orderPrice != p.price {
		return ErrOrderPriceMismatch
	}
	status := order.Status()
	if status != domain.OrderStatusOpen &&
		status != domain.OrderStatusPartiallyFilled {
		return ErrInvalidRestingStatus
	}
	if order.RemainingQuantity() <= 0 {
		return ErrInvalidRestingQty
	}
	if _, exists := p.index[order.ID()]; exists {
		return ErrDuplicateOrder
	}
	if back := p.orders.Back(); back != nil {
		if last, ok := back.Value.(*domain.Order); !ok || last == nil {
			return ErrCorruptPriceLevelOrder
		}
	}
	p.index[order.ID()] = p.orders.PushBack(order)
	return nil
}

func (p *PriceLevel) firstOrder() (*domain.Order, bool) {
	if p == nil || p.orders == nil {
		return nil, false
	}
	element := p.orders.Front()
	if element == nil {
		return nil, false
	}
	order, ok := element.Value.(*domain.Order)
	if !ok || order == nil {
		return nil, false
	}
	return order, true
}

func (p *PriceLevel) contains(order *domain.Order) bool {
	if p == nil || p.orders == nil || order == nil {
		return false
	}
	element, exists := p.index[order.ID()]
	return exists && element.Value == order
}

func (p *PriceLevel) removeFirstOrder() (*domain.Order, bool) {
	order, ok := p.firstOrder()
	if !ok {
		return nil, false
	}
	p.orders.Remove(p.orders.Front())
	delete(p.index, order.ID())
	return order, true
}

func (p *PriceLevel) removeOrder(id domain.OrderID) (*domain.Order, bool) {
	if p == nil || p.orders == nil || !id.IsValid() {
		return nil, false
	}
	element, exists := p.index[id]
	if !exists {
		return nil, false
	}
	order, ok := element.Value.(*domain.Order)
	if !ok || order == nil {
		return nil, false
	}
	p.orders.Remove(element)
	delete(p.index, id)
	return order, true
}
