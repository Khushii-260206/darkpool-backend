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
	for element := p.orders.Front(); element != nil; element = element.Next() {
		existingOrder, ok := element.Value.(*domain.Order)
		if !ok || existingOrder == nil {
			return ErrCorruptPriceLevelOrder
		}
		if existingOrder.ID() == order.ID() {
			return ErrDuplicateOrder
		}
	}
	p.orders.PushBack(order)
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

func (p *PriceLevel) snapshots() ([]OrderSnapshot, error) {
	if p == nil || p.orders == nil {
		return nil, ErrInvalidPriceLevel
	}
	snapshots := make([]OrderSnapshot, 0, p.orders.Len())
	for element := p.orders.Front(); element != nil; element = element.Next() {
		order, ok := element.Value.(*domain.Order)
		if !ok || order == nil {
			return nil, ErrCorruptPriceLevelOrder
		}
		price, hasPrice := order.Price()
		snapshots = append(snapshots, OrderSnapshot{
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
		})
	}
	return snapshots, nil
}

func (p *PriceLevel) removeFirstOrder() (*domain.Order, bool) {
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
	p.orders.Remove(element)
	return order, true
}

func (p *PriceLevel) removeOrder(id domain.OrderID) (*domain.Order, bool) {
	if p == nil || p.orders == nil || !id.IsValid() {
		return nil, false
	}
	for element := p.orders.Front(); element != nil; element = element.Next() {
		order, ok := element.Value.(*domain.Order)
		if !ok || order == nil {
			continue
		}
		if order.ID() == id {
			p.orders.Remove(element)
			return order, true
		}
	}
	return nil, false
}
