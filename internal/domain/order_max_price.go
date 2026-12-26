package domain

import "errors"

var (
	ErrMaxPriceRequired   = errors.New("market buy requires a max price")
	ErrMaxPriceNotAllowed = errors.New("max price is only valid on a new market buy")
)

func (o Order) MaxPrice() (Price, bool) {
	if o.maxPrice == nil {
		return Price{}, false
	}
	return *o.maxPrice, true
}

func (o Order) WithMaxPrice(price Price) (Order, error) {
	if o.status != OrderStatusNew || o.orderType != OrderTypeMarket || o.side != OrderSideBuy {
		return Order{}, ErrMaxPriceNotAllowed
	}
	validPrice, err := NewPrice(price.Symbol(), price.Units())
	if err != nil {
		return Order{}, err
	}
	if validPrice.Symbol() != o.symbol {
		return Order{}, ErrOrderPriceSymbolMismatch
	}
	if _, err := QuoteNotional(validPrice, o.quantity); err != nil {
		return Order{}, err
	}
	o.maxPrice = &validPrice
	return o, nil
}
