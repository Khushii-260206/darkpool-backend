package domain

import (
	"errors"
	"testing"
	"time"
)

func TestOrderDecrement(t *testing.T) {
	base, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbol("BTC-USDT", base, quote, 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	quantity := func(units int64) Quantity {
		value, err := NewQuantity(symbol, units)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	price, err := NewPrice(symbol, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	order, err := NewOrder(1, "c1", 1, symbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &price, quantity(1000), false, 1, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}

	if err := order.Decrement(quantity(100)); !errors.Is(err, ErrOrderNotDecrementable) {
		t.Errorf("new order: error = %v, want %v", err, ErrOrderNotDecrementable)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(quantity(300)); err != nil {
		t.Fatal(err)
	}
	for _, by := range []Quantity{{}, quantity(700), quantity(800)} {
		if err := order.Decrement(by); !errors.Is(err, ErrInvalidOrderDecrement) {
			t.Errorf("Decrement(%d) error = %v, want %v", by.Units(), err, ErrInvalidOrderDecrement)
		}
	}
	if err := order.Decrement(quantity(600)); err != nil {
		t.Fatal(err)
	}
	if order.Quantity().Units() != 400 || order.FilledUnits() != 300 || order.RemainingQuantity() != 100 {
		t.Errorf("quantity, filled, remaining = %d, %d, %d; want 400, 300, 100",
			order.Quantity().Units(), order.FilledUnits(), order.RemainingQuantity())
	}
	if order.Status() != OrderStatusPartiallyFilled {
		t.Errorf("status = %d, want partially filled", order.Status())
	}
}
