package orderbook

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var priceLevelTestID int64 = 2000

var priceLevelTestTime = time.Date(
	2026, time.December, 9,
	10, 30, 0, 0,
	time.UTC,
)

func newPriceLevelTestData(t *testing.T) (domain.Symbol, domain.Price, *PriceLevel) {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbol("BTC-USDT", base, quote, 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	level, err := NewPriceLevel(price)
	if err != nil {
		t.Fatal(err)
	}
	return symbol, price, level
}

func newPriceLevelTestOrder(
	t *testing.T,
	symbol domain.Symbol,
	price domain.Price,
	side domain.OrderSide,
	quantityUnits int64,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&priceLevelTestID, 1)
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("client-%d", id),
		domain.AccountID(1),
		symbol,
		side,
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		false,
		id,
		priceLevelTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func newOpenLimitOrder(
	t *testing.T,
	symbol domain.Symbol,
	price domain.Price,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	order := newPriceLevelTestOrder(t, symbol, price, side, 100)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	return order
}

func newPriceLevelTestMarketOrder(
	t *testing.T,
	symbol domain.Symbol,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&priceLevelTestID, 1)
	quantity, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("client-%d", id),
		domain.AccountID(1),
		symbol,
		side,
		domain.OrderTypeMarket,
		domain.TimeInForceIOC,
		nil,
		quantity,
		false,
		id,
		priceLevelTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	return &order
}
func TestNewPriceLevel(t *testing.T) {
	_, price, level := newPriceLevelTestData(t)
	if level == nil {
		t.Fatal("NewPriceLevel() returned nil")
	}
	if level.Price() != price {
		t.Error("PriceLevel has incorrect price")
	}
	if level.orders == nil {
		t.Error("PriceLevel order queue is nil")
	}
	if level.OrderCount() != 0 {
		t.Errorf("initial order count = %d, want 0", level.OrderCount())
	}
}

func TestNewPriceLevelRejectsInvalidPrice(t *testing.T) {
	_, err := NewPriceLevel(domain.Price{})
	if err == nil {
		t.Fatal("expected error for invalid price")
	}
}

func TestPriceLevelPrice(t *testing.T) {
	_, price, level := newPriceLevelTestData(t)
	if got := level.Price(); got != price {
		t.Errorf("Price() = %v, want %v", got, price)
	}
}

func TestPriceLevelOrderCount(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelIsEmpty(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	if !level.IsEmpty() {
		t.Error("new price level should be empty")
	}
}

func TestPriceLevelAddOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.addOrder(order); err != nil {
		t.Fatalf("AddOrder() error = %v", err)
	}
	if level.OrderCount() != 1 {
		t.Errorf("OrderCount() = %d, want 1", level.OrderCount())
	}
	if level.IsEmpty() {
		t.Error("price level should not be empty")
	}
}

func TestPriceLevelAddOrderRejectsNil(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	err := level.addOrder(nil)
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("AddOrder(nil) error = %v, want %v", err, ErrNilOrder)
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelAddOrderRejectsMarketOrder(t *testing.T) {
	symbol, _, level := newPriceLevelTestData(t)
	order := newPriceLevelTestMarketOrder(t, symbol, domain.OrderSideBuy)
	err := level.addOrder(order)
	if !errors.Is(err, ErrInvalidRestingOrder) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingOrder)
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelAddOrderRejectsDifferentSymbol(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	base, err := domain.NewAsset("ETH", "Ethereum", 8)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := domain.NewSymbol("ETH-USDT", base, quote, 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	otherPrice, err := domain.NewPrice(otherSymbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order := newOpenLimitOrder(
		t,
		otherSymbol,
		otherPrice,
		domain.OrderSideBuy,
	)
	err = level.addOrder(order)
	if !errors.Is(err, ErrOrderSymbolMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderSymbolMismatch)
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelAddOrderRejectsDifferentPrice(t *testing.T) {
	symbol, _, level := newPriceLevelTestData(t)
	differentPrice, err := domain.NewPrice(symbol, 60_100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order := newOpenLimitOrder(
		t,
		symbol,
		differentPrice,
		domain.OrderSideBuy,
	)
	err = level.addOrder(order)
	if !errors.Is(err, ErrOrderPriceMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderPriceMismatch)
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelAddOrderRejectsNewOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newPriceLevelTestOrder(
		t,
		symbol,
		price,
		domain.OrderSideBuy,
		100,
	)
	err := level.addOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelAddPartiallyFilledOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newPriceLevelTestOrder(
		t,
		symbol,
		price,
		domain.OrderSideBuy,
		200,
	)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	fill, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(fill); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusPartiallyFilled {
		t.Fatalf("status = %v, want PARTIALLY_FILLED", order.Status())
	}
	if err := level.addOrder(order); err != nil {
		t.Fatalf("AddOrder() rejected partially filled order: %v", err)
	}
	if level.OrderCount() != 1 {
		t.Errorf("OrderCount() = %d, want 1", level.OrderCount())
	}
	if order.RemainingQuantity() != 100 {
		t.Errorf("RemainingQuantity() = %d, want 100", order.RemainingQuantity())
	}
}

func TestPriceLevelAddOrderRejectsDuplicate(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.addOrder(order); err != nil {
		t.Fatal(err)
	}
	err := level.addOrder(order)
	if !errors.Is(err, ErrDuplicateOrder) {
		t.Errorf("second AddOrder() error = %v, want %v", err, ErrDuplicateOrder)
	}
	if level.OrderCount() != 1 {
		t.Errorf("OrderCount() = %d, want 1", level.OrderCount())
	}
}

func TestPriceLevelAddOrderRejectsFilledOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	fill, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(fill); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusFilled {
		t.Fatalf("status = %v, want FILLED", order.Status())
	}
	err = level.addOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if !level.IsEmpty() {
		t.Error("filled order should not be inserted")
	}
}

func TestPriceLevelAddOrderRejectsCancelledOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := order.Cancel(); err != nil {
		t.Fatal(err)
	}
	err := level.addOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if !level.IsEmpty() {
		t.Error("cancelled order should not be inserted")
	}
}

func TestPriceLevelAddOrderRejectsCorruptExistingEntry(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	level.orders.PushBack("not an order")
	err := level.addOrder(order)
	if !errors.Is(err, ErrCorruptPriceLevelOrder) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrCorruptPriceLevelOrder)
	}
	if level.OrderCount() != 1 {
		t.Errorf("OrderCount() = %d, want 1", level.OrderCount())
	}
}

func TestPriceLevelFirstOrderEmpty(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	order, ok := level.firstOrder()
	if ok {
		t.Error("FirstOrder() found an order in an empty level")
	}
	if order != nil {
		t.Error("FirstOrder() returned a non-nil order")
	}
}

func TestPriceLevelFirstOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.addOrder(order); err != nil {
		t.Fatal(err)
	}
	first, ok := level.firstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find the inserted order")
	}
	if first != order {
		t.Error("FirstOrder() did not return the original order")
	}
}

func TestPriceLevelMaintainsFIFOOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	orderA := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderB := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderC := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := level.addOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	first, ok := level.firstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find an order")
	}
	if first != orderA {
		t.Error("earliest inserted order should be first")
	}
	if level.OrderCount() != 3 {
		t.Errorf("OrderCount() = %d, want 3", level.OrderCount())
	}
}

func TestPriceLevelRemoveFirstOrderEmpty(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	order, ok := level.removeFirstOrder()
	if ok {
		t.Error("RemoveFirstOrder() found an order in an empty level")
	}
	if order != nil {
		t.Error("RemoveFirstOrder() returned a non-nil order")
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelRemoveFirstOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	orderA := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderB := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderC := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := level.addOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	removed, ok := level.removeFirstOrder()
	if !ok {
		t.Fatal("RemoveFirstOrder() did not remove an order")
	}
	if removed != orderA {
		t.Error("RemoveFirstOrder() did not return the earliest order")
	}
	if level.OrderCount() != 2 {
		t.Errorf("OrderCount() = %d, want 2", level.OrderCount())
	}
	first, ok := level.firstOrder()
	if !ok || first != orderB {
		t.Error("second order should become first after removal")
	}
	_ = orderC
}

func TestPriceLevelRemoveFirstOrderPreservesRemainingOrders(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	orderA := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderB := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.addOrder(orderA); err != nil {
		t.Fatal(err)
	}
	if err := level.addOrder(orderB); err != nil {
		t.Fatal(err)
	}
	removed, ok := level.removeFirstOrder()
	if !ok || removed != orderA {
		t.Fatal("expected first order to be removed")
	}
	first, ok := level.firstOrder()
	if !ok || first != orderB {
		t.Fatal("remaining order was not preserved")
	}
	if first.Status() != domain.OrderStatusOpen {
		t.Errorf("remaining order status = %v, want OPEN", first.Status())
	}
}

func TestPriceLevelRemoveOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	first := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	second := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	third := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	for _, order := range []*domain.Order{first, second, third} {
		if err := level.addOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	removed, ok := level.removeOrder(second.ID())
	if !ok {
		t.Fatal("RemoveOrder() failed to remove second order")
	}
	if removed != second {
		t.Error("RemoveOrder() returned the wrong order")
	}
	if level.OrderCount() != 2 {
		t.Errorf("OrderCount() = %d, want 2", level.OrderCount())
	}
	next, ok := level.firstOrder()
	if !ok || next != first {
		t.Error("first order should remain at the front")
	}
	removed, ok = level.removeOrder(third.ID())
	if !ok || removed != third {
		t.Error("RemoveOrder() failed to remove third order")
	}
	next, ok = level.firstOrder()
	if !ok || next != first {
		t.Error("first order should still be at the front")
	}
}

func TestPriceLevelRemoveOrderNotFound(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	removed, ok := level.removeOrder(domain.OrderID(999999999))
	if ok {
		t.Error("RemoveOrder() should return false for nonexistent order")
	}
	if removed != nil {
		t.Error("RemoveOrder() should return nil for nonexistent order")
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}

func TestPriceLevelRemoveOrderRejectsInvalidID(t *testing.T) {
	_, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(
		t,
		price.Symbol(),
		price,
		domain.OrderSideBuy,
	)
	if err := level.addOrder(order); err != nil {
		t.Fatal(err)
	}
	removed, ok := level.removeOrder(domain.OrderID(0))
	if ok || removed != nil {
		t.Error("RemoveOrder() should reject invalid order ID")
	}
	if level.OrderCount() != 1 {
		t.Error("invalid ID removal changed the price level")
	}
}

func TestNilPriceLevelMethods(t *testing.T) {
	var level *PriceLevel
	if got := level.Price(); got != (domain.Price{}) {
		t.Errorf("Price() on nil receiver = %v, want zero value", got)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() on nil receiver = %d, want 0", got)
	}
	if !level.IsEmpty() {
		t.Error("IsEmpty() on nil receiver should return true")
	}
	if err := level.addOrder(nil); !errors.Is(err, ErrNilOrder) {
		t.Errorf("AddOrder(nil) on nil receiver = %v, want %v", err, ErrNilOrder)
	}
	if order, ok := level.firstOrder(); ok || order != nil {
		t.Error("FirstOrder() on nil receiver should return (nil, false)")
	}
	if order, ok := level.removeFirstOrder(); ok || order != nil {
		t.Error("RemoveFirstOrder() on nil receiver should return (nil, false)")
	}
	if order, ok := level.removeOrder(domain.OrderID(1)); ok || order != nil {
		t.Error("RemoveOrder() on nil receiver should return (nil, false)")
	}
}
