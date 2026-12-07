package orderbook

import (
	"container/list"
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrNilOrder             = errors.New("order is nil")
	ErrInvalidRestingOrder  = errors.New("only limit orders can rest in the order book")
	ErrOrderPriceMismatch   = errors.New("order price does not match price level")
	ErrOrderSymbolMismatch  = errors.New("order symbol does not match price level")
	ErrInvalidRestingStatus = errors.New("order must be open or partially filled")
	ErrDuplicateOrder       = errors.New("order already exists in price level")
)

type PriceLevel struct {
	price  domain.Price
	orders *list.List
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
	}, nil
}

func (p *PriceLevel) Price() domain.Price {
	return p.price
}

func (p *PriceLevel) OrderCount() int {
	return p.orders.Len()
}

func (p *PriceLevel) IsEmpty() bool {
	return p.orders.Len() == 0
}

func (p *PriceLevel) AddOrder(order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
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
	for element := p.orders.Front(); element != nil; element = element.Next() {
		existingOrder, ok := element.Value.(*domain.Order)
		if !ok {
			return fmt.Errorf("invalid order type stored in price level")
		}
		if existingOrder.ID() == order.ID() {
			return ErrDuplicateOrder
		}
	}
	p.orders.PushBack(order)
	return nil
}

func (p *PriceLevel) FirstOrder() (*domain.Order, bool) {
	element := p.orders.Front()
	if element == nil {
		return nil, false
	}
	order, ok := element.Value.(*domain.Order)
	if !ok {
		return nil, false
	}
	return order, true
}

func (p *PriceLevel) RemoveFirstOrder() (*domain.Order, bool) {
	element := p.orders.Front()
	if element == nil {
		return nil, false
	}
	order, ok := element.Value.(*domain.Order)
	if !ok {
		return nil, false
	}
	p.orders.Remove(element)
	return order, true
}

func (p *PriceLevel) RemoveOrder(id domain.OrderID) (*domain.Order, bool) {
	for element := p.orders.Front(); element != nil; element = element.Next() {
		order, ok := element.Value.(*domain.Order)
		if !ok {
			continue
		}
		if order.ID() == id {
			p.orders.Remove(element)
			return order, true
		}
	}
	return nil, false
}
