package domain

import (
	"errors"
	"testing"
	"time"
)

func TestOrderReplaced(t *testing.T) {
	base, err := NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbolWithConfig("BTC-USD", base, quote, 5, 10, SymbolConfig{
		MinQuantity: 20,
		MaxQuantity: 1000,
		Status:      SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	price := Price{symbol: symbol, units: 100}
	quantity := func(units int64) Quantity { return Quantity{symbol: symbol, units: units} }
	order, err := NewOrder(1, "c", 1, symbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &price, quantity(100), false, 1, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := order.Replaced(price, quantity(50)); !errors.Is(err, ErrOrderNotAmendable) {
		t.Fatalf("new order error = %v", err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(quantity(30)); err != nil {
		t.Fatal(err)
	}

	replaced, err := order.Replaced(Price{symbol: symbol, units: 105}, quantity(50))
	if err != nil {
		t.Fatal(err)
	}
	newPrice, _ := replaced.Price()
	oldPrice, _ := order.Price()
	if newPrice.Units() != 105 || replaced.Quantity().Units() != 50 || replaced.FilledUnits() != 30 || oldPrice.Units() != 100 || order.Quantity().Units() != 100 {
		t.Fatalf("replaced = %+v, original = %+v", replaced, order)
	}

	for name, tc := range map[string]struct {
		price    Price
		quantity Quantity
		want     error
	}{
		"off tick":        {Price{symbol: symbol, units: 101}, quantity(50), ErrPriceNotOnTick},
		"zero price":      {Price{symbol: symbol}, quantity(50), ErrInvalidPrice},
		"off lot":         {price, quantity(55), ErrQuantityNotOnLot},
		"below minimum":   {price, quantity(10), ErrQuantityBelowMinimum},
		"above maximum":   {price, quantity(1010), ErrQuantityAboveMaximum},
		"equal to filled": {price, quantity(30), ErrAmendQuantityNotAboveFilled},
		"other quantity":  {price, Quantity{}, ErrOrderQuantitySymbolMismatch},
	} {
		if _, err := order.Replaced(tc.price, tc.quantity); !errors.Is(err, tc.want) {
			t.Errorf("%s error = %v, want %v", name, err, tc.want)
		}
	}

	reduced := order
	reduced.filledUnits = 0
	for name, tc := range map[string]struct {
		current int64
		price   Price
		amended int64
		want    error
	}{
		"repeat below minimum":       {10, price, 10, nil},
		"raise to the minimum":       {10, price, 20, nil},
		"price change below minimum": {10, Price{symbol: symbol, units: 105}, 10, ErrQuantityBelowMinimum},
		"reduce a normal order":      {100, price, 10, ErrQuantityBelowMinimum},
		"zero quantity":              {10, price, 0, ErrInvalidQuantity},
	} {
		reduced.quantity = quantity(tc.current)
		if _, err := reduced.Replaced(tc.price, quantity(tc.amended)); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", name, err, tc.want)
		}
	}

	market := order
	market.orderType = OrderTypeMarket
	if _, err := market.Replaced(price, quantity(50)); !errors.Is(err, ErrOrderNotAmendable) {
		t.Errorf("market order error = %v", err)
	}
}
