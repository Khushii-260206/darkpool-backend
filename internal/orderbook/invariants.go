package orderbook

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var ErrBookInvariant = errors.New("order book invariant violated")

func (o *OrderBook) CheckInvariants() error {
	bidOrders, err := o.checkSide(domain.OrderSideBuy, o.bids, o.bidLevels)
	if err != nil {
		return err
	}
	askOrders, err := o.checkSide(domain.OrderSideSell, o.asks, o.askLevels)
	if err != nil {
		return err
	}
	if resting := bidOrders + askOrders; resting != len(o.orders) {
		return violation("index holds %d orders, price levels hold %d", len(o.orders), resting)
	}
	if len(o.bids) > 0 && len(o.asks) > 0 {
		bid, ask := o.bids[0].price.Units(), o.asks[0].price.Units()
		if bid >= ask {
			return violation("book is crossed: best bid %d, best ask %d", bid, ask)
		}
	}
	return nil
}

func (o *OrderBook) checkSide(
	side domain.OrderSide,
	levels []*PriceLevel,
	byPrice map[int64]*PriceLevel,
) (int, error) {
	if len(levels) != len(byPrice) {
		return 0, violation("side %d has %d sorted levels and %d indexed levels", side, len(levels), len(byPrice))
	}
	total := 0
	for i, level := range levels {
		if level == nil || level.IsEmpty() {
			return 0, violation("side %d level %d is empty", side, i)
		}
		price := level.price.Units()
		if level.price.Symbol() != o.symbol {
			return 0, violation("level %d belongs to another symbol", price)
		}
		if byPrice[price] != level {
			return 0, violation("level %d is not indexed by its price", price)
		}
		if i > 0 {
			previous := levels[i-1].price.Units()
			outOfOrder := price >= previous
			if side == domain.OrderSideSell {
				outOfOrder = price <= previous
			}
			if outOfOrder {
				return 0, violation("side %d levels are not in priority order at %d", side, price)
			}
		}
		for element := level.orders.Front(); element != nil; element = element.Next() {
			order, ok := element.Value.(*domain.Order)
			if !ok || order == nil {
				return 0, violation("level %d holds an invalid element", price)
			}
			if err := o.checkResting(order, side, level.price); err != nil {
				return 0, err
			}
			total++
		}
	}
	return total, nil
}

func (o *OrderBook) checkResting(
	order *domain.Order,
	side domain.OrderSide,
	levelPrice domain.Price,
) error {
	id := order.ID()
	if o.orders[id] != order {
		return violation("order %d is not the indexed order", id)
	}
	if order.Side() != side || order.Symbol() != o.symbol || order.Type() != domain.OrderTypeLimit {
		return violation("order %d does not belong on this side", id)
	}
	if price, ok := order.Price(); !ok || price != levelPrice {
		return violation("order %d price does not match its level", id)
	}
	if status := order.Status(); status != domain.OrderStatusOpen && status != domain.OrderStatusPartiallyFilled {
		return violation("order %d is resting with status %d", id, status)
	}
	if order.RemainingQuantity() <= 0 {
		return violation("order %d has nothing left to fill", id)
	}
	return nil
}

func violation(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBookInvariant, fmt.Sprintf(format, args...))
}
