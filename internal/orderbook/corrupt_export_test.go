package orderbook

import "gitlab.com/Khushii_260206/darkpool-backend/internal/domain"

func (o *OrderBook) CorruptStatus(id domain.OrderID) {
	_ = o.orders[id].Cancel()
}

func (o *OrderBook) CorruptIndex(id domain.OrderID) {
	delete(o.orders, id)
}

func (o *OrderBook) CorruptDuplicate(id domain.OrderID) {
	order := o.orders[id]
	o.levelOf(order).orders.PushBack(order)
}

func (o *OrderBook) CorruptElement(id domain.OrderID) {
	o.levelOf(o.orders[id]).orders.PushBack("not an order")
}

func (o *OrderBook) CorruptNilLevel() {
	o.asks = append(o.asks, nil)
}

func (o *OrderBook) CorruptSide() {
	level := o.asks[0]
	price := level.Price().Units()
	o.asks = o.asks[1:]
	delete(o.askLevels, price)
	o.bids = append(o.bids, level)
	o.bidLevels[price] = level
}
