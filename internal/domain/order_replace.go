package domain

func (o Order) Replaced(price Price, quantity Quantity) (Order, error) {
	if o.status != OrderStatusOpen && o.status != OrderStatusPartiallyFilled {
		return Order{}, ErrOrderNotAmendable
	}
	if o.orderType != OrderTypeLimit {
		return Order{}, ErrOrderNotAmendable
	}
	validPrice, err := NewPrice(price.Symbol(), price.Units())
	if err != nil {
		return Order{}, err
	}
	if validPrice.Symbol() != o.symbol {
		return Order{}, ErrOrderPriceSymbolMismatch
	}
	if quantity.Symbol() != o.symbol {
		return Order{}, ErrOrderQuantitySymbolMismatch
	}
	validateQuantity := o.symbol.ValidateQuantity
	belowMinimum := uint64(o.quantity.Units()) < o.symbol.MinQuantity()
	if belowMinimum && o.price != nil && validPrice == *o.price && quantity.Units() <= o.quantity.Units() {
		validateQuantity = o.symbol.ValidateExecutionQuantity
	}
	if err := validateQuantity(uint64(quantity.Units())); err != nil {
		return Order{}, err
	}
	if quantity.Units() <= o.filledUnits {
		return Order{}, ErrAmendQuantityNotAboveFilled
	}
	if _, err := QuoteNotional(validPrice, quantity); err != nil {
		return Order{}, err
	}
	o.price = &validPrice
	o.quantity = quantity
	return o, nil
}
