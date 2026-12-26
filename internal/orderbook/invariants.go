package orderbook

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var ErrBookInvariant = errors.New("order book invariant violated")

func (o *OrderBook) CheckInvariants() error {
	bidOrders, err := o.checkSide(domain.OrderSideBuy, &o.bids, o.bidLevels)
	if err != nil {
		return err
	}
	askOrders, err := o.checkSide(domain.OrderSideSell, &o.asks, o.askLevels)
	if err != nil {
		return err
	}
	if resting := bidOrders + askOrders; resting != len(o.orders) {
		return violation("index holds %d orders, price levels hold %d", len(o.orders), resting)
	}
	bestBid, hasBid := o.bids.first()
	bestAsk, hasAsk := o.asks.first()
	if hasBid && hasAsk {
		bid, ask := bestBid.price.Units(), bestAsk.price.Units()
		if bid >= ask {
			return violation("book is crossed: best bid %d, best ask %d", bid, ask)
		}
	}
	return nil
}

func (o *OrderBook) checkSide(
	side domain.OrderSide,
	tree *levelTree,
	byPrice map[int64]*PriceLevel,
) (int, error) {
	if tree.len() != len(byPrice) {
		return 0, violation("side %d has %d sorted levels and %d indexed levels", side, tree.len(), len(byPrice))
	}
	if err := checkBalance(tree.root); err != nil {
		return 0, err
	}
	total, visited, previous := 0, 0, int64(0)
	var sideErr error
	tree.walk(func(key int64, level *PriceLevel) bool {
		if level == nil || level.IsEmpty() {
			sideErr = violation("side %d level %d is empty", side, visited)
			return false
		}
		price := level.price.Units()
		if level.price.Symbol() != o.symbol {
			sideErr = violation("level %d belongs to another symbol", price)
			return false
		}
		if byPrice[price] != level {
			sideErr = violation("level %d is not indexed by its price", price)
			return false
		}
		outOfOrder := price >= previous
		expectedKey := -price
		if side == domain.OrderSideSell {
			outOfOrder, expectedKey = price <= previous, price
		}
		if key != expectedKey || visited > 0 && outOfOrder {
			sideErr = violation("side %d levels are not in priority order at %d", side, price)
			return false
		}
		previous = price
		visited++
		if level.orders.Len() != len(level.index) {
			sideErr = violation("level %d queues %d orders and indexes %d", price, level.orders.Len(), len(level.index))
			return false
		}
		for element := level.orders.Front(); element != nil; element = element.Next() {
			order, ok := element.Value.(*domain.Order)
			if !ok || order == nil {
				sideErr = violation("level %d holds an invalid element", price)
				return false
			}
			if level.index[order.ID()] != element {
				sideErr = violation("order %d is not indexed by level %d", order.ID(), price)
				return false
			}
			if err := o.checkResting(order, side, level.price); err != nil {
				sideErr = err
				return false
			}
			total++
		}
		return true
	})
	return total, sideErr
}

func checkBalance(node *levelNode) error {
	if node == nil {
		return nil
	}
	left, right := height(node.left), height(node.right)
	if node.height != 1+max(left, right) || left-right > 1 || right-left > 1 {
		return violation("level tree is unbalanced at key %d", node.key)
	}
	if err := checkBalance(node.left); err != nil {
		return err
	}
	return checkBalance(node.right)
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
