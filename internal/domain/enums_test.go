package domain

import "testing"

func TestEnumDBMappingsRoundTrip(t *testing.T) {
	sides := map[string]OrderSide{"buy": OrderSideBuy, "sell": OrderSideSell}
	for s, v := range sides {
		got, err := v.DBValue()
		if err != nil || got != s {
			t.Errorf("OrderSide %v: DBValue() = %q, %v; want %q", v, got, err, s)
		}
		back, err := ParseOrderSide(s)
		if err != nil || back != v {
			t.Errorf("ParseOrderSide(%q) = %v, %v; want %v", s, back, err, v)
		}
	}
	types := map[string]OrderType{"limit": OrderTypeLimit, "market": OrderTypeMarket}
	for s, v := range types {
		got, err := v.DBValue()
		if err != nil || got != s {
			t.Errorf("OrderType %v: DBValue() = %q, %v; want %q", v, got, err, s)
		}
		back, err := ParseOrderType(s)
		if err != nil || back != v {
			t.Errorf("ParseOrderType(%q) = %v, %v; want %v", s, back, err, v)
		}
	}
	tifs := map[string]TimeInForce{"gtc": TimeInForceGTC, "ioc": TimeInForceIOC, "fok": TimeInForceFOK}
	for s, v := range tifs {
		got, err := v.DBValue()
		if err != nil || got != s {
			t.Errorf("TimeInForce %v: DBValue() = %q, %v; want %q", v, got, err, s)
		}
		back, err := ParseTimeInForce(s)
		if err != nil || back != v {
			t.Errorf("ParseTimeInForce(%q) = %v, %v; want %v", s, back, err, v)
		}
	}
	statuses := map[string]OrderStatus{
		"new": OrderStatusNew, "open": OrderStatusOpen,
		"partially_filled": OrderStatusPartiallyFilled, "filled": OrderStatusFilled,
		"canceled": OrderStatusCancelled, "rejected": OrderStatusRejected,
		"expired": OrderStatusExpired,
	}
	for s, v := range statuses {
		got, err := v.DBValue()
		if err != nil || got != s {
			t.Errorf("OrderStatus %v: DBValue() = %q, %v; want %q", v, got, err, s)
		}
		back, err := ParseOrderStatus(s)
		if err != nil || back != v {
			t.Errorf("ParseOrderStatus(%q) = %v, %v; want %v", s, back, err, v)
		}
	}
	symStatuses := map[string]SymbolStatus{
		"trading": SymbolStatusTrading, "halted": SymbolStatusHalted, "disabled": SymbolStatusDisabled,
	}
	for s, v := range symStatuses {
		got, err := v.DBValue()
		if err != nil || got != s {
			t.Errorf("SymbolStatus %v: DBValue() = %q, %v; want %q", v, got, err, s)
		}
		back, err := ParseSymbolStatus(s)
		if err != nil || back != v {
			t.Errorf("ParseSymbolStatus(%q) = %v, %v; want %v", s, back, err, v)
		}
	}
}

func TestEnumDBMappingsRejectInvalid(t *testing.T) {
	if _, err := OrderSide(0).DBValue(); err != ErrInvalidOrderSide {
		t.Errorf("OrderSide(0): got %v", err)
	}
	if _, err := ParseOrderSide("BUY"); err != ErrInvalidOrderSide {
		t.Errorf("ParseOrderSide(BUY): got %v", err)
	}
	if _, err := OrderType(0).DBValue(); err != ErrInvalidOrderType {
		t.Errorf("OrderType(0): got %v", err)
	}
	if _, err := ParseOrderType(""); err != ErrInvalidOrderType {
		t.Errorf("ParseOrderType(empty): got %v", err)
	}
	if _, err := TimeInForce(0).DBValue(); err != ErrInvalidTimeInForce {
		t.Errorf("TimeInForce(0): got %v", err)
	}
	if _, err := ParseTimeInForce("GTC"); err != ErrInvalidTimeInForce {
		t.Errorf("ParseTimeInForce(GTC): got %v", err)
	}
	if _, err := OrderStatus(0).DBValue(); err != ErrInvalidOrderStatus {
		t.Errorf("OrderStatus(0): got %v", err)
	}
	if _, err := ParseOrderStatus("cancelled"); err != ErrInvalidOrderStatus {
		t.Errorf("ParseOrderStatus(cancelled): got %v", err)
	}
	if _, err := SymbolStatus(0).DBValue(); err != ErrInvalidSymbolStatus {
		t.Errorf("SymbolStatus(0): got %v", err)
	}
	if _, err := ParseSymbolStatus("TRADING"); err != ErrInvalidSymbolStatus {
		t.Errorf("ParseSymbolStatus(TRADING): got %v", err)
	}
}
