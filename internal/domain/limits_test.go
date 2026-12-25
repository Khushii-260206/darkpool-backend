package domain

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestOrderRejectsNotionalOverflow(t *testing.T) {
	account, symbol, _, _ := newOrderTestData(t)
	price, err := NewPrice(symbol, 100_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := NewQuantity(symbol, int64(symbol.MaxQuantity()))
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewOrder(1, "huge", account, symbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &price, quantity, false, 1, time.Now())
	if !errors.Is(err, ErrNotionalOverflow) {
		t.Fatalf("NewOrder() error = %v, want %v", err, ErrNotionalOverflow)
	}
}

func TestLongestAssetCodesFormASymbol(t *testing.T) {
	base, err := NewAsset("AAAAAAAAAAAAAAAA", "Base", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := NewAsset("BBBBBBBBBBBBBBBB", "Quote", 0)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbol(base.Code()+"-"+quote.Code(), base, quote, 1, 1)
	if err != nil || !symbol.IsValid() {
		t.Fatalf("NewSymbol() error = %v, valid = %v", err, symbol.IsValid())
	}
}

func TestTextFieldsRejectUnstorableCharacters(t *testing.T) {
	account, symbol, quantity, price := newOrderTestData(t)
	for _, text := range []string{"a\x00b", "a\xffb"} {
		if _, err := NewAsset("BTC", text, 8); !errors.Is(err, ErrInvalidAssetName) {
			t.Errorf("NewAsset(%q) error = %v, want %v", text, err, ErrInvalidAssetName)
		}
		_, err := NewOrder(1, text, account, symbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &price, quantity, false, 1, time.Now())
		if !errors.Is(err, ErrInvalidClientOrderID) {
			t.Errorf("NewOrder(%q) error = %v, want %v", text, err, ErrInvalidClientOrderID)
		}
	}
}

func TestSymbolEnforcesMinimumAboveLot(t *testing.T) {
	base, quote := newSymbolTestAssets(t)
	symbol, err := NewSymbolWithConfig("BTC-USDT", base, quote, 10_000, 100, SymbolConfig{
		MinQuantity: 300,
		MaxQuantity: 1_000,
		Status:      SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := symbol.ValidateQuantity(200); !errors.Is(err, ErrQuantityBelowMinimum) {
		t.Errorf("ValidateQuantity(200) error = %v, want %v", err, ErrQuantityBelowMinimum)
	}
	if err := symbol.ValidateQuantity(300); err != nil {
		t.Errorf("ValidateQuantity(300) error = %v", err)
	}
}

func TestSymbolIsValidRejectsInexactTickAndLot(t *testing.T) {
	symbol := newSymbolTestSymbol(t)
	symbol.tickSize = 1
	symbol.lotSize = 1
	symbol.minQuantity = 1
	symbol.maxQuantity = math.MaxInt64
	if symbol.IsValid() {
		t.Error("symbol with inexact tick and lot reported valid")
	}
}

func TestOrderPartialFillsAccumulate(t *testing.T) {
	account, symbol, _, price := newOrderTestData(t)
	quantity, err := NewQuantity(symbol, 1_000)
	if err != nil {
		t.Fatal(err)
	}
	order, err := NewOrder(1, "partial", account, symbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &price, quantity, false, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	fill := func(units int64) error {
		part, err := NewQuantity(symbol, units)
		if err != nil {
			t.Fatal(err)
		}
		return order.ApplyFill(part)
	}
	for _, units := range []int64{400, 300} {
		if err := fill(units); err != nil {
			t.Fatal(err)
		}
	}
	if order.FilledUnits() != 700 || order.Status() != OrderStatusPartiallyFilled {
		t.Fatalf("filled = %d, status = %d", order.FilledUnits(), order.Status())
	}
	if err := fill(400); !errors.Is(err, ErrOrderOverfill) {
		t.Fatalf("overfill error = %v, want %v", err, ErrOrderOverfill)
	}
}

func TestNewOrderRequiresSequenceTimeAndTIF(t *testing.T) {
	account, symbol, quantity, price := newOrderTestData(t)
	now := time.Date(2026, time.December, 26, 12, 0, 0, 0, time.FixedZone("IST", 19800))
	build := func(tif TimeInForce, sequence int64, at time.Time) (Order, error) {
		return NewOrder(1, "rules", account, symbol, OrderSideBuy, OrderTypeLimit, tif, &price, quantity, false, sequence, at)
	}
	if _, err := build(TimeInForceGTC, 0, now); !errors.Is(err, ErrInvalidOrderSequence) {
		t.Errorf("sequence error = %v", err)
	}
	if _, err := build(TimeInForceGTC, 1, time.Time{}); !errors.Is(err, ErrInvalidOrderTimestamp) {
		t.Errorf("timestamp error = %v", err)
	}
	if _, err := build(0, 1, now); !errors.Is(err, ErrInvalidTimeInForce) {
		t.Errorf("time in force error = %v", err)
	}
	order, err := build(TimeInForceGTC, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if order.CreatedAt().Location() != time.UTC || !order.CreatedAt().Equal(now) {
		t.Errorf("CreatedAt() = %v, want UTC %v", order.CreatedAt(), now.UTC())
	}
}
