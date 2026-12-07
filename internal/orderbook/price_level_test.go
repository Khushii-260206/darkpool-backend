package orderbook

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestNewPriceLevel(t *testing.T) {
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
		t.Fatalf("NewPriceLevel() error = %v", err)
	}
	if level == nil {
		t.Fatal("NewPriceLevel() returned nil")
	}
	if level.price != price {
		t.Error("PriceLevel has incorrect price")
	}
	if level.orders == nil {
		t.Fatal("PriceLevel order queue is nil")
	}
	if level.orders.Len() != 0 {
		t.Errorf("initial queue length = %d, want 0", level.orders.Len())
	}
}

func TestNewPriceLevelRejectsInvalidPrice(t *testing.T) {
	_, err := NewPriceLevel(domain.Price{})
	if err == nil {
		t.Fatal("NewPriceLevel() expected an error for invalid price")
	}
}

func TestPriceLevelPrice(t *testing.T) {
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
		t.Fatalf("NewPriceLevel() error = %v", err)
	}
	if got := level.Price(); got != price {
		t.Errorf("Price() = %v, want %v", got, price)
	}
}

func TestPriceLevelOrderCount(t *testing.T) {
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
		t.Fatalf("NewPriceLevel() error = %v", err)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelIsEmpty(t *testing.T) {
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
	if !level.IsEmpty() {
		t.Error("new price level should be empty")
	}
}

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

func newOpenLimitOrder(
	t *testing.T,
	symbol domain.Symbol,
	price domain.Price,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	accountID, err := domain.NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(accountID, symbol, side, domain.OrderTypeLimit, &price, quantity)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestPriceLevelAddOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.AddOrder(order); err != nil {
		t.Fatalf("AddOrder() error = %v", err)
	}
	if got := level.OrderCount(); got != 1 {
		t.Errorf("OrderCount() = %d, want 1", got)
	}
	if level.IsEmpty() {
		t.Error("price level should not be empty after adding an order")
	}
}

func TestPriceLevelAddOrderRejectsNil(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	err := level.AddOrder(nil)
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("AddOrder(nil) error = %v, want %v", err, ErrNilOrder)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelAddOrderRejectsMarketOrder(t *testing.T) {
	symbol, _, level := newPriceLevelTestData(t)
	accountID, err := domain.NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(accountID, symbol, domain.OrderSideBuy, domain.OrderTypeMarket, nil, quantity)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	err = level.AddOrder(&order)
	if !errors.Is(err, ErrInvalidRestingOrder) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingOrder)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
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
	symbol, err := domain.NewSymbol("ETH-USDT", base, quote, 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	err = level.AddOrder(order)
	if !errors.Is(err, ErrOrderSymbolMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderSymbolMismatch)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelAddOrderRejectsDifferentPrice(t *testing.T) {
	symbol, _, level := newPriceLevelTestData(t)
	differentPrice, err := domain.NewPrice(symbol, 60_100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order := newOpenLimitOrder(t,
		symbol,
		differentPrice,
		domain.OrderSideBuy,
	)
	err = level.AddOrder(order)
	if !errors.Is(err, ErrOrderPriceMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderPriceMismatch)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelAddOrderRejectsNewOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	accountID, err := domain.NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(accountID, symbol, domain.OrderSideBuy, domain.OrderTypeLimit, &price, quantity)
	if err != nil {
		t.Fatal(err)
	}
	err = level.AddOrder(&order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelAddPartiallyFilledOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	accountID, err := domain.NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 200)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(accountID, symbol, domain.OrderSideBuy, domain.OrderTypeLimit, &price, quantity)
	if err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("order status = %v, want PARTIALLY_FILLED", order.Status())
	}
	if err := level.AddOrder(&order); err != nil {
		t.Fatalf("AddOrder() rejected partially filled order: %v", err)
	}
	if got := level.OrderCount(); got != 1 {
		t.Errorf("OrderCount() = %d, want 1", got)
	}
	if got := order.RemainingQuantity(); got != 100 {
		t.Errorf("RemainingQuantity() = %d, want 100", got)
	}
}

func TestPriceLevelAddOrderRejectsDuplicate(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.AddOrder(order); err != nil {
		t.Fatalf("first AddOrder() error = %v", err)
	}
	err := level.AddOrder(order)
	if !errors.Is(err, ErrDuplicateOrder) {
		t.Errorf("second AddOrder() error = %v, want %v", err, ErrDuplicateOrder)
	}
	if got := level.OrderCount(); got != 1 {
		t.Errorf("OrderCount() = %d, want 1", got)
	}
}

func TestPriceLevelFirstOrderEmpty(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	order, ok := level.FirstOrder()
	if ok {
		t.Error("FirstOrder() found an order in an empty price level")
	}
	if order != nil {
		t.Error("FirstOrder() returned a non-nil order for an empty price level")
	}
}

func TestPriceLevelFirstOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find the inserted order")
	}
	if first != order {
		t.Error("FirstOrder() did not return the original order pointer")
	}
	if got := level.OrderCount(); got != 1 {
		t.Errorf("OrderCount() = %d, want 1", got)
	}
}

func TestPriceLevelMaintainsFIFOOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	orderA := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderB := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderC := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := level.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}

	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find an order")
	}
	if first != orderA {
		t.Error("FirstOrder() did not return the earliest inserted order")
	}
	if got := level.OrderCount(); got != 3 {
		t.Errorf("OrderCount() = %d, want 3", got)
	}
}

func TestPriceLevelRemoveFirstOrderEmpty(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	order, ok := level.RemoveFirstOrder()
	if ok {
		t.Error("RemoveFirstOrder() found an order in an empty price level")
	}
	if order != nil {
		t.Error("RemoveFirstOrder() returned a non-nil order for an empty price level")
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
		if err := level.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	removed, ok := level.RemoveFirstOrder()
	if !ok {
		t.Fatal("RemoveFirstOrder() did not remove an order")
	}
	if removed != orderA {
		t.Error("RemoveFirstOrder() did not return the earliest inserted order")
	}
	if got := level.OrderCount(); got != 2 {
		t.Errorf("OrderCount() = %d, want 2", got)
	}
	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find the next order")
	}
	if first != orderB {
		t.Error("second order should become the first order after removal")
	}
}

func TestPriceLevelRemoveFirstOrderPreservesRemainingOrders(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	orderA := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	orderB := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := level.AddOrder(orderA); err != nil {
		t.Fatal(err)
	}
	if err := level.AddOrder(orderB); err != nil {
		t.Fatal(err)
	}
	removed, ok := level.RemoveFirstOrder()
	if !ok {
		t.Fatal("RemoveFirstOrder() did not remove an order")
	}
	if removed != orderA {
		t.Fatal("removed order is not orderA")
	}
	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find the remaining order")
	}
	if first != orderB {
		t.Error("remaining order pointer was not preserved")
	}
	if got := first.Status(); got != domain.OrderStatusOpen {
		t.Errorf("remaining order status = %v, want OPEN", got)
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
		t.Fatalf("order status = %v, want FILLED", order.Status())
	}
	err = level.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelAddOrderRejectsCancelledOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	order := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	if err := order.Cancel(); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Fatalf("order status = %v, want CANCELLED", order.Status())
	}
	err := level.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if got := level.OrderCount(); got != 0 {
		t.Errorf("OrderCount() = %d, want 0", got)
	}
}

func TestPriceLevelRemoveOrder(t *testing.T) {
	symbol, price, level := newPriceLevelTestData(t)
	first := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	second := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	third := newOpenLimitOrder(t, symbol, price, domain.OrderSideBuy)
	for _, order := range []*domain.Order{first, second, third} {
		if err := level.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	removed, ok := level.RemoveOrder(second.ID())
	if !ok {
		t.Fatal("RemoveOrder() failed to remove the second order")
	}
	if removed != second {
		t.Error("RemoveOrder() returned the wrong order")
	}
	if level.OrderCount() != 2 {
		t.Errorf("OrderCount() = %d, want 2", level.OrderCount())
	}
	next, ok := level.FirstOrder()
	if !ok || next != first {
		t.Error("first order should remain at the front")
	}
	removed, ok = level.RemoveOrder(third.ID())
	if !ok || removed != third {
		t.Error("RemoveOrder() failed to remove the third order")
	}
	next, ok = level.FirstOrder()
	if !ok || next != first {
		t.Error("first order should still be at the front")
	}
}

func TestPriceLevelRemoveOrderNotFound(t *testing.T) {
	_, _, level := newPriceLevelTestData(t)
	removed, ok := level.RemoveOrder(domain.OrderID{})
	if ok {
		t.Error("RemoveOrder() should return false for a nonexistent order")
	}
	if removed != nil {
		t.Error("RemoveOrder() should return nil for a nonexistent order")
	}
	if !level.IsEmpty() {
		t.Error("price level should remain empty")
	}
}
