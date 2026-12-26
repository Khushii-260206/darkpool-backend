package matching

import (
	"cmp"
	"slices"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

type oracleOrder struct {
	id       domain.OrderID
	account  domain.AccountID
	side     domain.OrderSide
	market   bool
	tif      domain.TimeInForce
	postOnly bool
	price    int64
	quantity int64
	filled   int64
	arrival  int
	status   domain.OrderStatus
}

type oracleTrade struct {
	maker    domain.OrderID
	taker    domain.OrderID
	price    int64
	quantity int64
}

type oracle struct {
	mode      SelfTradePrevention
	bandBPS   int64
	reference int64
	minimum   int64
	halted    bool
	arrivals  int
	resting   []oracleOrder
}

func (o *oracle) find(id domain.OrderID) int {
	return slices.IndexFunc(o.resting, func(r oracleOrder) bool { return r.id == id })
}

func (o *oracle) side(side domain.OrderSide) []oracleOrder {
	orders := []oracleOrder{}
	for _, r := range o.resting {
		if r.side == side {
			orders = append(orders, r)
		}
	}
	slices.SortFunc(orders, func(a, b oracleOrder) int {
		byPrice := cmp.Compare(a.price, b.price)
		if side == domain.OrderSideBuy {
			byPrice = -byPrice
		}
		return cmp.Or(byPrice, cmp.Compare(a.arrival, b.arrival))
	})
	return orders
}

func (o *oracle) opposite(order oracleOrder) []oracleOrder {
	side := domain.OrderSideSell
	if order.side == domain.OrderSideSell {
		side = domain.OrderSideBuy
	}
	orders := o.side(side)
	return slices.DeleteFunc(orders, func(maker oracleOrder) bool {
		if order.market {
			return false
		}
		if order.side == domain.OrderSideBuy {
			return maker.price > order.price
		}
		return maker.price < order.price
	})
}

func (o *oracle) outsideBand(order oracleOrder) bool {
	if o.bandBPS == 0 || order.market {
		return false
	}
	return order.price*10_000 < o.reference*(10_000-o.bandBPS) ||
		order.price*10_000 > o.reference*(10_000+o.bandBPS)
}

func (o *oracle) canFill(order oracleOrder) bool {
	needed := order.quantity - order.filled
	for _, maker := range o.opposite(order) {
		if maker.account == order.account {
			if o.mode == SelfTradeCancelOldest {
				continue
			}
			return false
		}
		needed -= maker.quantity - maker.filled
		if needed <= 0 {
			return true
		}
	}
	return false
}

func (o *oracle) place(order oracleOrder) (oracleOrder, []oracleTrade, RejectCode) {
	order.status = domain.OrderStatusNew
	switch {
	case o.halted:
		return order, nil, RejectSymbolNotTrading
	case o.find(order.id) >= 0:
		return order, nil, RejectDuplicateOrder
	case o.outsideBand(order):
		return order, nil, RejectPriceOutsideBand
	case order.postOnly && len(o.opposite(order)) > 0:
		return order, nil, RejectPostOnlyWouldTrade
	case order.tif == domain.TimeInForceFOK && !o.canFill(order):
		return order, nil, RejectInsufficientLiquidity
	}
	return o.match(order)
}

func (o *oracle) match(order oracleOrder) (oracleOrder, []oracleTrade, RejectCode) {
	trades := []oracleTrade{}
	code := RejectNone
	order.status = domain.OrderStatusOpen
	for _, maker := range o.opposite(order) {
		remaining := order.quantity - order.filled
		if remaining == 0 || order.status == domain.OrderStatusCancelled {
			break
		}
		at := o.find(maker.id)
		makerRemaining := maker.quantity - maker.filled
		amount := min(remaining, makerRemaining)
		if maker.account != order.account {
			trades = append(trades, oracleTrade{maker.id, order.id, maker.price, amount})
			order.filled += amount
			o.resting[at].filled += amount
			o.resting[at].status = domain.OrderStatusPartiallyFilled
			if amount == makerRemaining {
				o.resting = slices.Delete(o.resting, at, at+1)
			}
			continue
		}
		if o.mode == SelfTradeCancelNewest {
			order.status, code = domain.OrderStatusCancelled, RejectSelfTrade
			break
		}
		if o.mode == SelfTradeCancelOldest {
			o.resting = slices.Delete(o.resting, at, at+1)
			continue
		}
		if amount == makerRemaining {
			o.resting = slices.Delete(o.resting, at, at+1)
		} else {
			o.resting[at].quantity -= amount
		}
		if amount == remaining {
			order.status = domain.OrderStatusCancelled
		} else {
			order.quantity -= amount
		}
	}
	switch {
	case order.status == domain.OrderStatusCancelled:
	case order.filled == order.quantity:
		order.status = domain.OrderStatusFilled
	case order.market || order.tif == domain.TimeInForceIOC:
		order.status = domain.OrderStatusCancelled
	default:
		if order.filled > 0 {
			order.status = domain.OrderStatusPartiallyFilled
		}
		o.arrivals++
		order.arrival = o.arrivals
		o.resting = append(o.resting, order)
	}
	return order, trades, code
}

func (o *oracle) cancel(id domain.OrderID, account domain.AccountID) RejectCode {
	at := o.find(id)
	if at < 0 || o.resting[at].account != account {
		return RejectOrderNotFound
	}
	o.resting = slices.Delete(o.resting, at, at+1)
	return RejectNone
}

func (o *oracle) amend(id domain.OrderID, account domain.AccountID, price, quantity int64) (oracleOrder, []oracleTrade, RejectCode) {
	at := o.find(id)
	if at < 0 || o.resting[at].account != account {
		return oracleOrder{}, nil, RejectOrderNotFound
	}
	current := o.resting[at]
	reducing := price == current.price && quantity <= current.quantity
	if quantity < o.minimum && (!reducing || current.quantity >= o.minimum) {
		return current, nil, RejectQuantityBelowMinimum
	}
	if quantity <= current.filled {
		return current, nil, RejectInvalidAmend
	}
	if reducing {
		o.resting[at].quantity = quantity
		return o.resting[at], nil, RejectNone
	}
	replacement := current
	replacement.price, replacement.quantity = price, quantity
	switch {
	case o.halted:
		return current, nil, RejectSymbolNotTrading
	case o.outsideBand(replacement):
		return current, nil, RejectPriceOutsideBand
	case replacement.postOnly && len(o.opposite(replacement)) > 0:
		return current, nil, RejectPostOnlyWouldTrade
	}
	o.resting = slices.Delete(o.resting, at, at+1)
	return o.match(replacement)
}

func (o *oracle) state() [2][]oracleOrder {
	var state [2][]oracleOrder
	for i, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		for _, r := range o.side(side) {
			state[i] = append(state[i], oracleOrder{id: r.id, account: r.account, price: r.price, quantity: r.quantity, filled: r.filled, status: r.status})
		}
	}
	return state
}
