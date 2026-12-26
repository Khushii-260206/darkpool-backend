package domain

import (
	"errors"
	"testing"
	"time"
)

func TestWithMaxPrice(t *testing.T) {
	btc, _ := NewAsset("BTC", "Bitcoin", 0)
	eth, _ := NewAsset("ETH", "Ether", 0)
	usd, _ := NewAsset("USD", "US Dollar", 2)
	symbol, err := NewSymbol("BTC-USD", btc, usd, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewSymbol("ETH-USD", eth, usd, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	quantity, _ := NewQuantity(symbol, 2)
	price, _ := NewPrice(symbol, 100)
	otherPrice, _ := NewPrice(other, 100)
	newOrder := func(side OrderSide, orderType OrderType, limit *Price) Order {
		order, err := NewOrder(1, "c", 1, symbol, side, orderType, TimeInForceIOC, limit, quantity, false, 1, time.Unix(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		return order
	}

	market := newOrder(OrderSideBuy, OrderTypeMarket, nil)
	capped, err := market.WithMaxPrice(price)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := capped.MaxPrice(); !ok || got != price {
		t.Fatalf("MaxPrice() = %v, %v", got, ok)
	}
	if _, ok := capped.Price(); ok {
		t.Error("max price became a limit price")
	}
	if _, ok := market.MaxPrice(); ok {
		t.Error("original order changed")
	}

	opened := market
	if err := opened.Open(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		order Order
		price Price
		err   error
	}{
		{"sell", newOrder(OrderSideSell, OrderTypeMarket, nil), price, ErrMaxPriceNotAllowed},
		{"limit", newOrder(OrderSideBuy, OrderTypeLimit, &price), price, ErrMaxPriceNotAllowed},
		{"not new", opened, price, ErrMaxPriceNotAllowed},
		{"other symbol", market, otherPrice, ErrOrderPriceSymbolMismatch},
		{"off tick", market, Price{symbol: symbol, units: 101}, ErrPriceNotOnTick},
		{"no price", market, Price{}, ErrInvalidPriceSymbol},
		{"notional overflow", market, Price{symbol: symbol, units: 9223372036854775805}, ErrNotionalOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.order.WithMaxPrice(tt.price); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}
}
