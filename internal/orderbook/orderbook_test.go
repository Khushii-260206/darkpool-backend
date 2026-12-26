package orderbook

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var orderBookTestID int64 = 1000

var orderBookTestTime = time.Date(
	2026, time.December, 9,
	10, 30, 0, 0,
	time.UTC,
)

func newOrderBookTestSymbol(t *testing.T) domain.Symbol {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 5)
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
	return symbol
}

func newOrderBookTestSymbolWithConfig(t *testing.T) domain.Symbol {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 5)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbolWithConfig(
		"BTC-USDT",
		base,
		quote,
		1000,
		100,
		domain.SymbolConfig{
			MinQuantity:  200,
			MaxQuantity:  10_000,
			PriceBandBPS: 500,
			Status:       domain.SymbolStatusTrading,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return symbol
}

func newOrderBookTestOrder(
	t *testing.T,
	symbol domain.Symbol,
	priceUnits int64,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&orderBookTestID, 1)
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatalf("failed to create price: %v", err)
	}
	quantity, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatalf("failed to create quantity: %v", err)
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
		orderBookTestTime,
	)
	if err != nil {
		t.Fatalf("failed to create order: %v", err)
	}
	if err := order.Open(); err != nil {
		t.Fatalf("failed to open order: %v", err)
	}
	return &order
}

func newOrderBookTestOrderForAccount(
	t *testing.T,
	symbol domain.Symbol,
	accountID domain.AccountID,
	priceUnits int64,
	side domain.OrderSide,
	quantityUnits int64,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&orderBookTestID, 1)
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("client-%d", id),
		accountID,
		symbol,
		side,
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		false,
		id,
		orderBookTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	return &order
}

func newOrderBookTestIncomingOrder(
	t *testing.T,
	symbol domain.Symbol,
	priceUnits int64,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&orderBookTestID, 1)
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatal(err)
	}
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
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		false,
		id,
		orderBookTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func newOrderBookTestIncomingOrderWithQuantity(
	t *testing.T,
	symbol domain.Symbol,
	priceUnits int64,
	side domain.OrderSide,
	quantityUnits int64,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&orderBookTestID, 1)
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatal(err)
	}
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
		orderBookTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func newOrderBookTestMarketOrder(
	t *testing.T,
	symbol domain.Symbol,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&orderBookTestID, 1)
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
		orderBookTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func newTestOrderBook(t *testing.T) *OrderBook {
	t.Helper()
	book, err := NewOrderBook(newOrderBookTestSymbol(t))
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func TestNewOrderBook(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatalf("NewOrderBook() error = %v", err)
	}
	if book == nil {
		t.Fatal("NewOrderBook() returned nil")
	}
	if book.symbol != symbol {
		t.Error("order book has incorrect symbol")
	}
	if book.bids.len() != 0 {
		t.Error("bids should be initialized and empty")
	}
	if book.asks.len() != 0 {
		t.Error("asks should be initialized and empty")
	}
	if book.bidLevels == nil {
		t.Error("bidLevels map is nil")
	}
	if book.askLevels == nil {
		t.Error("askLevels map is nil")
	}
	if book.orders == nil {
		t.Error("orders map is nil")
	}
}

func TestNewOrderBookRejectsInvalidSymbol(t *testing.T) {
	var symbol domain.Symbol
	book, err := NewOrderBook(symbol)
	if err == nil {
		t.Fatal("expected an error for invalid symbol")
	}
	if book != nil {
		t.Error("expected nil order book")
	}
}

func TestNewOrderBookPreservesSymbolConfiguration(t *testing.T) {
	symbol := newOrderBookTestSymbolWithConfig(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	got := book.Symbol()
	if got.MinQuantity() != 200 {
		t.Errorf("minimum quantity = %d, want 200", got.MinQuantity())
	}
	if got.MaxQuantity() != 10_000 {
		t.Errorf("maximum quantity = %d, want 10000", got.MaxQuantity())
	}
	if got.PriceBandBPS() != 500 {
		t.Errorf("price band = %d, want 500", got.PriceBandBPS())
	}
	if !got.IsTrading() {
		t.Error("symbol should remain trading")
	}
}

func TestOrderBookSymbol(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	if got := book.Symbol(); got != symbol {
		t.Errorf("Symbol() = %v, want %v", got, symbol)
	}
}

func TestOrderBookBestBidEmpty(t *testing.T) {
	book := newTestOrderBook(t)
	price, ok := book.BestBid()
	if ok {
		t.Error("BestBid() should return false for an empty book")
	}
	if price != (domain.Price{}) {
		t.Error("BestBid() should return zero-value price")
	}
}

func TestOrderBookBestAskEmpty(t *testing.T) {
	book := newTestOrderBook(t)
	price, ok := book.BestAsk()
	if ok {
		t.Error("BestAsk() should return false for an empty book")
	}
	if price != (domain.Price{}) {
		t.Error("BestAsk() should return zero-value price")
	}
}

func TestOrderBookAddBuyOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if book.bids.len() != 1 {
		t.Fatalf("bid levels = %d, want 1", book.bids.len())
	}
	if book.asks.len() != 0 {
		t.Errorf("ask levels = %d, want 0", book.asks.len())
	}
	bestBid, ok := book.BestBid()
	if !ok {
		t.Fatal("BestBid() did not find inserted bid")
	}
	if bestBid.Units() != 60_000_000_000 {
		t.Errorf("best bid = %d", bestBid.Units())
	}
}

func TestOrderBookAddSellOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_100_000_000, domain.OrderSideSell,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if book.asks.len() != 1 {
		t.Fatalf("ask levels = %d, want 1", book.asks.len())
	}
	if book.bids.len() != 0 {
		t.Errorf("bid levels = %d, want 0", book.bids.len())
	}
	bestAsk, ok := book.BestAsk()
	if !ok {
		t.Fatal("BestAsk() did not find inserted ask")
	}
	if bestAsk.Units() != 60_100_000_000 {
		t.Errorf("best ask = %d", bestAsk.Units())
	}
}

func TestOrderBookMaintainsBidPricePriority(t *testing.T) {
	book := newTestOrderBook(t)
	prices := []int64{
		59_800_000_000,
		60_000_000_000,
		59_900_000_000,
	}
	for _, price := range prices {
		order := newOrderBookTestOrder(
			t, book.Symbol(), price, domain.OrderSideBuy,
		)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	expected := []int64{
		60_000_000_000,
		59_900_000_000,
		59_800_000_000,
	}
	if book.bids.len() != len(expected) {
		t.Fatalf("bid levels = %d, want %d", book.bids.len(), len(expected))
	}
	for i, level := range book.bids.all() {
		if got := level.Price().Units(); got != expected[i] {
			t.Errorf("bid level %d = %d, want %d", i, got, expected[i])
		}
	}
}

func TestOrderBookMaintainsAskPricePriority(t *testing.T) {
	book := newTestOrderBook(t)
	prices := []int64{
		60_300_000_000,
		60_100_000_000,
		60_200_000_000,
	}
	for _, price := range prices {
		order := newOrderBookTestOrder(
			t, book.Symbol(), price, domain.OrderSideSell,
		)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	expected := []int64{
		60_100_000_000,
		60_200_000_000,
		60_300_000_000,
	}
	if book.asks.len() != len(expected) {
		t.Fatalf("ask levels = %d, want %d", book.asks.len(), len(expected))
	}
	for i, level := range book.asks.all() {
		if got := level.Price().Units(); got != expected[i] {
			t.Errorf("ask level %d = %d, want %d", i, got, expected[i])
		}
	}
}

func TestOrderBookReusesBidPriceLevel(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	orderA := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	orderB := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	orderC := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	if book.bids.len() != 1 {
		t.Fatalf("bid levels = %d, want 1", book.bids.len())
	}
	level := book.bidLevels[60_000_000_000]
	if level == nil {
		t.Fatal("expected existing bid level")
	}
	if got := level.OrderCount(); got != 3 {
		t.Errorf("OrderCount() = %d, want 3", got)
	}
	first, ok := level.firstOrder()
	if !ok || first.ID() != orderA.ID() {
		t.Error("first order should be the earliest inserted order")
	}
}

func TestOrderBookReusesAskPriceLevel(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	orderA := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	orderB := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	orderC := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	if book.asks.len() != 1 {
		t.Fatalf("ask levels = %d, want 1", book.asks.len())
	}
	level := book.askLevels[60_100_000_000]
	if level == nil {
		t.Fatal("expected existing ask level")
	}
	if got := level.OrderCount(); got != 3 {
		t.Errorf("OrderCount() = %d, want 3", got)
	}
	first, ok := level.firstOrder()
	if !ok || first.ID() != orderA.ID() {
		t.Error("first order should be the earliest inserted order")
	}
}

func TestOrderBookAddOrderRejectsNil(t *testing.T) {
	book := newTestOrderBook(t)
	err := book.AddOrder(nil)
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("AddOrder(nil) error = %v, want %v", err, ErrNilOrder)
	}
	if len(book.orders) != 0 {
		t.Error("order book should remain unchanged")
	}
}

func TestOrderBookRejectsDifferentSymbol(t *testing.T) {
	book := newTestOrderBook(t)
	eth, err := domain.NewAsset("ETH", "Ethereum", 5)
	if err != nil {
		t.Fatal(err)
	}
	usdt, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := domain.NewSymbol("ETH-USDT", eth, usdt, 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(
		t, otherSymbol, 60_000_000_000, domain.OrderSideBuy,
	)
	err = book.AddOrder(order)
	if !errors.Is(err, ErrOrderSymbolMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderSymbolMismatch)
	}
	if len(book.orders) != 0 {
		t.Error("order book should remain unchanged")
	}
}

func TestOrderBookRejectsMarketOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestMarketOrder(
		t, book.Symbol(), domain.OrderSideBuy,
	)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	err := book.AddOrder(order)
	if !errors.Is(err, ErrInvalidOrderType) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidOrderType)
	}
	if len(book.orders) != 0 {
		t.Error("market order should not rest in the book")
	}
}

func TestOrderBookRejectsNewOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestIncomingOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	err := book.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if len(book.orders) != 0 {
		t.Error("NEW order should not be inserted")
	}
}

func TestOrderBookRejectsFilledOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	remaining, err := domain.NewQuantity(book.Symbol(), order.RemainingQuantity())
	if err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(remaining); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusFilled {
		t.Fatalf("status = %v, want FILLED", order.Status())
	}
	err = book.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
}

func TestOrderBookRejectsCancelledOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := order.Cancel(); err != nil {
		t.Fatal(err)
	}
	err := book.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
}

func TestOrderBookRejectsDuplicateOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	err := book.AddOrder(order)
	if !errors.Is(err, ErrDuplicateOrder) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrDuplicateOrder)
	}
	if len(book.orders) != 1 {
		t.Errorf("global order index size = %d, want 1", len(book.orders))
	}
	if book.bids.at(0).OrderCount() != 1 {
		t.Errorf("bid order count = %d, want 1", book.bids.at(0).OrderCount())
	}
}

func TestOrderBookValidateIncomingOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestIncomingOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.ValidateIncomingOrder(order); err != nil {
		t.Fatalf("ValidateIncomingOrder() error = %v", err)
	}
}

func TestOrderBookValidateIncomingOrderRejectsNil(t *testing.T) {
	book := newTestOrderBook(t)
	if err := book.ValidateIncomingOrder(nil); !errors.Is(err, ErrNilOrder) {
		t.Errorf("expected %v, got %v", ErrNilOrder, err)
	}
}

func TestOrderBookValidateIncomingOrderRejectsWrongStatus(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	err := book.ValidateIncomingOrder(order)
	if !errors.Is(err, ErrInvalidIncomingOrderStatus) {
		t.Errorf("expected %v, got %v", ErrInvalidIncomingOrderStatus, err)
	}
}

func TestOrderBookIndexesBuyOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	indexedOrder, exists := book.orders[order.ID()]
	if !exists {
		t.Fatal("buy order missing from global index")
	}
	if indexedOrder == order {
		t.Error("order book must store an independent order copy")
	}
	if indexedOrder.ID() != order.ID() {
		t.Error("indexed order ID does not match")
	}
}

func TestOrderBookIndexesSellOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideSell,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	indexedOrder, exists := book.orders[order.ID()]
	if !exists {
		t.Fatal("sell order missing from global index")
	}
	if indexedOrder == order {
		t.Error("order book must store an independent order copy")
	}
	if indexedOrder.ID() != order.ID() {
		t.Error("indexed order ID does not match")
	}
}

func TestOrderBookGetOrderSnapshot(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy)

	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}

	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("GetOrderSnapshot() did not find order")
	}

	if snapshot.ID != order.ID() {
		t.Error("incorrect order ID")
	}
	if snapshot.AccountID != order.AccountID() {
		t.Error("incorrect account ID")
	}
	if snapshot.Symbol != order.Symbol() {
		t.Error("incorrect symbol")
	}
	if snapshot.Side != order.Side() {
		t.Error("incorrect side")
	}
	if snapshot.Type != order.Type() {
		t.Error("incorrect order type")
	}
	if !snapshot.HasPrice || snapshot.Price.Units() != 60_000_000_000 {
		t.Error("incorrect snapshot price")
	}
	if snapshot.Quantity.Units() != order.Quantity().Units() {
		t.Error("incorrect snapshot quantity")
	}
	if snapshot.Status != domain.OrderStatusOpen {
		t.Error("incorrect snapshot status")
	}

	snapshot.Status = domain.OrderStatusCancelled

	current, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("order disappeared after modifying snapshot")
	}
	if current.Status != domain.OrderStatusOpen {
		t.Error("modifying snapshot changed book order")
	}
}

func TestOrderBookGetOrderSnapshotNotFound(t *testing.T) {
	book := newTestOrderBook(t)
	snapshot, exists := book.GetOrderSnapshot(domain.OrderID(999999999))
	if exists {
		t.Error("found nonexistent order")
	}
	if snapshot != (OrderSnapshot{}) {
		t.Error("expected empty snapshot")
	}
}

func TestOrderBookRemoveBidLevel(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	book.removeBidLevel(60_000_000_000)
	if book.bids.len() != 0 {
		t.Errorf("bid levels = %d, want 0", book.bids.len())
	}
	if _, exists := book.bidLevels[60_000_000_000]; exists {
		t.Error("bid level still exists in price map")
	}
}

func TestOrderBookRemoveAskLevel(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideSell,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	book.removeAskLevel(60_000_000_000)
	if book.asks.len() != 0 {
		t.Errorf("ask levels = %d, want 0", book.asks.len())
	}
	if _, exists := book.askLevels[60_000_000_000]; exists {
		t.Error("ask level still exists in price map")
	}
}

func TestOrderBookCancelBuyOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("caller-owned order status = %v, want OPEN", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order remains in global index")
	}
	if book.bids.len() != 0 || len(book.bidLevels) != 0 {
		t.Error("empty bid level was not removed")
	}
}

func TestOrderBookCancelSellOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideSell,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("caller-owned order status = %v, want OPEN", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order remains in global index")
	}
	if book.asks.len() != 0 || len(book.askLevels) != 0 {
		t.Error("empty ask level was not removed")
	}
}

func TestOrderBookCancelOrderNotFound(t *testing.T) {
	book := newTestOrderBook(t)
	err := book.CancelOrder(domain.OrderID(999999999))
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("expected %v, got %v", ErrOrderNotFound, err)
	}
}

func TestOrderBookCancelOrderTwice(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	err := book.CancelOrder(order.ID())
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("expected %v, got %v", ErrOrderNotFound, err)
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("caller-owned order status = %v, want OPEN", order.Status())
	}
}

func TestOrderBookCancelKeepsNonEmptyPriceLevel(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	first := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	second := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(first); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(second); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(first.ID()); err != nil {
		t.Fatal(err)
	}
	if book.bids.len() != 1 {
		t.Fatalf("bid levels = %d, want 1", book.bids.len())
	}
	if book.bids.at(0).OrderCount() != 1 {
		t.Errorf("remaining orders = %d, want 1", book.bids.at(0).OrderCount())
	}
	next, ok := book.bids.at(0).firstOrder()
	if !ok || next.ID() != second.ID() {
		t.Error("second order should remain in price level")
	}
}

func TestOrderBookCancelBestBidPromotesNextLevel(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	best := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	next := newOrderBookTestOrder(t, symbol, 59_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(best); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(next); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(best.ID()); err != nil {
		t.Fatal(err)
	}
	bestBid, ok := book.BestBid()
	if !ok || bestBid.Units() != 59_000_000_000 {
		t.Errorf("best bid = %v, want 59000000000", bestBid)
	}
}

func TestOrderBookCancelBestAskPromotesNextLevel(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	best := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	next := newOrderBookTestOrder(t, symbol, 61_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(best); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(next); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(best.ID()); err != nil {
		t.Fatal(err)
	}
	bestAsk, ok := book.BestAsk()
	if !ok || bestAsk.Units() != 61_000_000_000 {
		t.Errorf("best ask = %v, want 61000000000", bestAsk)
	}
}

func TestOrderBookCancelPartiallyFilledOrder(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}

	quantity, err := domain.NewQuantity(symbol, 200)
	if err != nil {
		t.Fatal(err)
	}

	id := atomic.AddInt64(&orderBookTestID, 1)
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("client-%d", id),
		domain.AccountID(1),
		symbol,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		false,
		id,
		orderBookTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(&order); err != nil {
		t.Fatal(err)
	}

	fill, err := domain.NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.ApplyOrderFill(order.ID(), fill); err != nil {
		t.Fatal(err)
	}

	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("partially filled order should remain in book")
	}
	if snapshot.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("status = %v, want PARTIALLY_FILLED", snapshot.Status)
	}
	if snapshot.FilledUnits != 100 {
		t.Errorf("filled units = %d, want 100", snapshot.FilledUnits)
	}
	if snapshot.RemainingQuantity != 100 {
		t.Errorf("remaining quantity = %d, want 100", snapshot.RemainingQuantity)
	}

	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}

	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order should be removed from book")
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Error("caller-owned order should remain unchanged")
	}
}

func TestOrderBookBestOpposingOrderSnapshot(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	firstAsk := newOrderBookTestOrder(t, symbol, 61_000_000_000, domain.OrderSideSell)
	bestAsk := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	secondAtBest := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	for _, order := range []*domain.Order{
		firstAsk,
		bestAsk,
		secondAtBest,
	} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	best, ok := book.BestOpposingOrderSnapshot(domain.OrderSideBuy)
	if !ok {
		t.Fatal("BestOpposingOrderSnapshot() did not find ask")
	}
	if best.ID != bestAsk.ID() {
		t.Error("expected oldest order at best ask price")
	}
}

func TestOrderBookBestOpposingOrderSnapshotForSell(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()

	lowerBid := newOrderBookTestOrder(t, symbol, 59_000_000_000, domain.OrderSideBuy)
	bestBid := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)

	if err := book.AddOrder(lowerBid); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(bestBid); err != nil {
		t.Fatal(err)
	}

	best, ok := book.BestOpposingOrderSnapshot(domain.OrderSideSell)
	if !ok {
		t.Fatal("BestOpposingOrderSnapshot() did not find bid")
	}
	if best.ID != bestBid.ID() {
		t.Error("expected highest bid")
	}
}

func TestOrderBookBestOpposingOrderSnapshotEmpty(t *testing.T) {
	book := newTestOrderBook(t)
	for _, side := range []domain.OrderSide{
		domain.OrderSideBuy,
		domain.OrderSideSell,
	} {
		if _, ok := book.BestOpposingOrderSnapshot(side); ok {
			t.Errorf("expected no opposing order for side %v", side)
		}
	}
}

func TestOrderBookBestOpposingOrderSnapshotIsDetachedFromBook(t *testing.T) {
	book := newTestOrderBook(t)
	ask := newOrderBookTestOrder(t, book.Symbol(), 60_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(ask); err != nil {
		t.Fatal(err)
	}
	best, ok := book.BestOpposingOrderSnapshot(domain.OrderSideBuy)
	if !ok {
		t.Fatal("expected best ask")
	}
	best.Status = domain.OrderStatusFilled
	best.RemainingQuantity = 0
	again, ok := book.BestOpposingOrderSnapshot(domain.OrderSideBuy)
	if !ok || again.Status == best.Status || again.RemainingQuantity == best.RemainingQuantity {
		t.Error("mutating a snapshot must not change the book")
	}
}

func TestOrderBookRemoveFilledOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	remaining, err := domain.NewQuantity(
		book.Symbol(),
		order.RemainingQuantity(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.orders[order.ID()].ApplyFill(remaining); err != nil {
		t.Fatal(err)
	}
	if book.orders[order.ID()].Status() != domain.OrderStatusFilled {
		t.Fatal("book-owned order should be FILLED")
	}
	if err := book.RemoveFilledOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("filled order remains in global index")
	}
	if book.bids.len() != 0 || len(book.bidLevels) != 0 {
		t.Error("filled order price level was not removed")
	}
}

func TestOrderBookRemoveFilledOrderRejectsOpenOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t, book.Symbol(), 60_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	err := book.RemoveFilledOrder(order.ID())
	if !errors.Is(err, ErrOrderNotFilled) {
		t.Errorf("expected %v, got %v", ErrOrderNotFilled, err)
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); !exists {
		t.Error("open order should remain in book")
	}
}

func TestOrderBookRemoveFilledOrderNotFound(t *testing.T) {
	book := newTestOrderBook(t)
	err := book.RemoveFilledOrder(domain.OrderID(999999999))
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("expected %v, got %v", ErrOrderNotFound, err)
	}
}

func TestOrderBookCanFullyFillWithSufficientLiquidity(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	maker := newOrderBookTestOrderForAccount(
		t, symbol, 2,
		60_000_000_000,
		domain.OrderSideSell,
		1000,
	)
	if err := book.AddOrder(maker); err != nil {
		t.Fatal(err)
	}
	incoming := newOrderBookTestIncomingOrder(
		t, symbol, 60_000_000_000, domain.OrderSideBuy,
	)
	canFill, err := book.CanFullyFill(incoming)
	if err != nil {
		t.Fatalf("CanFullyFill() error = %v", err)
	}
	if !canFill {
		t.Error("CanFullyFill() = false, want true")
	}
}

func TestOrderBookCanFullyFillRejectsInsufficientLiquidity(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	maker := newOrderBookTestOrderForAccount(
		t, symbol, 2,
		60_000_000_000,
		domain.OrderSideSell,
		100,
	)
	if err := book.AddOrder(maker); err != nil {
		t.Fatal(err)
	}
	incoming := newOrderBookTestIncomingOrderWithQuantity(
		t, symbol, 60_000_000_000,
		domain.OrderSideBuy,
		200,
	)
	canFill, err := book.CanFullyFill(incoming)
	if err != nil {
		t.Fatalf("CanFullyFill() error = %v", err)
	}
	if canFill {
		t.Error("CanFullyFill() = true, want false")
	}
}

func TestOrderBookCanFullyFillRejectsSelfOwnedBestMaker(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	maker := newOrderBookTestOrderForAccount(
		t, symbol, 1,
		60_000_000_000,
		domain.OrderSideSell,
		1000,
	)
	if err := book.AddOrder(maker); err != nil {
		t.Fatal(err)
	}
	incoming := newOrderBookTestIncomingOrder(
		t, symbol, 60_000_000_000, domain.OrderSideBuy,
	)
	canFill, err := book.CanFullyFill(incoming)
	if err != nil {
		t.Fatalf("CanFullyFill() error = %v", err)
	}
	if canFill {
		t.Error("CanFullyFill() = true, want false for self-owned maker")
	}
	if snapshot, ok := book.GetOrderSnapshot(maker.ID()); !ok || snapshot.RemainingQuantity != 1000 {
		t.Error("CanFullyFill() modified maker quantity")
	}
}

func TestOrderBookCanFullyFillRejectsSelfOwnedMakerAfterExternalMaker(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	externalMaker := newOrderBookTestOrderForAccount(
		t, symbol, 2,
		60_000_000_000,
		domain.OrderSideSell,
		500,
	)
	selfMaker := newOrderBookTestOrderForAccount(
		t, symbol, 1,
		61_000_000_000,
		domain.OrderSideSell,
		500,
	)
	if err := book.AddOrder(externalMaker); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(selfMaker); err != nil {
		t.Fatal(err)
	}
	incoming := newOrderBookTestIncomingOrderWithQuantity(
		t, symbol, 61_000_000_000,
		domain.OrderSideBuy,
		600,
	)
	canFill, err := book.CanFullyFill(incoming)
	if err != nil {
		t.Fatalf("CanFullyFill() error = %v", err)
	}
	if canFill {
		t.Error("CanFullyFill() = true, want false")
	}
	if snapshot, ok := book.GetOrderSnapshot(externalMaker.ID()); !ok || snapshot.RemainingQuantity != 500 {
		t.Error("external maker was modified")
	}
	if snapshot, ok := book.GetOrderSnapshot(selfMaker.ID()); !ok || snapshot.RemainingQuantity != 500 {
		t.Error("self maker was modified")
	}
}

func TestOrderBookCanFullyFillRejectsNonNewOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t,
		book.Symbol(),
		60_000_000_000,
		domain.OrderSideBuy,
	)
	canFill, err := book.CanFullyFill(order)
	if canFill {
		t.Error("CanFullyFill() = true, want false")
	}
	if !errors.Is(err, ErrInvalidIncomingOrderStatus) {
		t.Errorf("CanFullyFill() error = %v, want %v", err, ErrInvalidIncomingOrderStatus)
	}
}

func TestOrderBookCanFullyFillRejectsDuplicateOrder(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(
		t,
		book.Symbol(),
		60_000_000_000,
		domain.OrderSideBuy,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	canFill, err := book.CanFullyFill(order)
	if canFill {
		t.Error("CanFullyFill() = true, want false")
	}
	if !errors.Is(err, ErrDuplicateOrder) {
		t.Errorf("CanFullyFill() error = %v, want %v", err, ErrDuplicateOrder)
	}
}

func TestOrderBookCanFullyFillDoesNotModifyIncomingOrder(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	maker := newOrderBookTestOrderForAccount(
		t,
		symbol,
		2,
		60_000_000_000,
		domain.OrderSideSell,
		1000,
	)
	if err := book.AddOrder(maker); err != nil {
		t.Fatal(err)
	}
	incoming := newOrderBookTestIncomingOrder(
		t,
		symbol,
		60_000_000_000,
		domain.OrderSideBuy,
	)
	originalStatus := incoming.Status()
	originalFilledUnits := incoming.FilledUnits()
	originalRemaining := incoming.RemainingQuantity()
	_, err := book.CanFullyFill(incoming)
	if err != nil {
		t.Fatal(err)
	}
	if incoming.Status() != originalStatus {
		t.Error("CanFullyFill() changed incoming order status")
	}
	if incoming.FilledUnits() != originalFilledUnits {
		t.Error("CanFullyFill() changed incoming filled quantity")
	}
	if incoming.RemainingQuantity() != originalRemaining {
		t.Error("CanFullyFill() changed incoming remaining quantity")
	}
}

func TestOrderBookOpposingOrderSnapshotsPreservePriceTimePriority(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	first := newOrderBookTestOrder(t, symbol, 103_000, domain.OrderSideSell)
	second := newOrderBookTestOrder(t, symbol, 101_000, domain.OrderSideSell)
	third := newOrderBookTestOrder(t, symbol, 101_000, domain.OrderSideSell)
	for _, order := range []*domain.Order{first, second, third} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	snapshots, err := book.OpposingOrderSnapshots(domain.OrderSideBuy)
	if err != nil {
		t.Fatalf("OpposingOrderSnapshots() error = %v", err)
	}
	if len(snapshots) != 3 {
		t.Fatalf("snapshot count = %d, want 3", len(snapshots))
	}
	expected := []domain.OrderID{
		second.ID(),
		third.ID(),
		first.ID(),
	}
	for i, snapshot := range snapshots {
		if snapshot.ID != expected[i] {
			t.Errorf("snapshot[%d].ID = %d, want %d", i, snapshot.ID, expected[i])
		}
	}
	for _, order := range []*domain.Order{first, second, third} {
		if snapshot, ok := book.GetOrderSnapshot(order.ID()); !ok || snapshot.FilledUnits != 0 {
			t.Errorf("order %d was unexpectedly modified", order.ID())
		}
	}
}

func TestOrderBookOpposingOrderSnapshotsRejectInvalidSide(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	_, err = book.OpposingOrderSnapshots(domain.OrderSide(0))
	if !errors.Is(err, ErrInvalidOrderSide) {
		t.Errorf("error = %v, want %v", err, ErrInvalidOrderSide)
	}
}

func TestOrderBookApplyPartialOrderFill(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrderForAccount(
		t, book.Symbol(), domain.AccountID(1),
		60_000_000_000, domain.OrderSideSell, 200,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	fill, err := domain.NewQuantity(book.Symbol(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.ValidateOrderFill(order.ID(), fill); err != nil {
		t.Fatal(err)
	}
	if err := book.ApplyOrderFill(order.ID(), fill); err != nil {
		t.Fatal(err)
	}
	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("partially filled order should remain in book")
	}
	if snapshot.FilledUnits != 100 {
		t.Errorf("FilledUnits = %d, want 100", snapshot.FilledUnits)
	}
	if snapshot.RemainingQuantity != 100 {
		t.Errorf("RemainingQuantity = %d, want 100", snapshot.RemainingQuantity)
	}
	if snapshot.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("Status = %v, want PARTIALLY_FILLED", snapshot.Status)
	}
}

func TestOrderBookApplyFullOrderFill(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrder(t, book.Symbol(), 60_000_000_000, domain.OrderSideSell)

	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}

	fill, err := domain.NewQuantity(book.Symbol(), 100)
	if err != nil {
		t.Fatal(err)
	}

	if err := book.ApplyOrderFill(order.ID(), fill); err != nil {
		t.Fatalf("ApplyOrderFill() error = %v", err)
	}

	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("fully filled order should be removed from the book")
	}
}

func TestOrderBookRejectsInvalidFillWithoutMutation(t *testing.T) {
	book := newTestOrderBook(t)
	order := newOrderBookTestOrderForAccount(
		t, book.Symbol(), domain.AccountID(1),
		60_000_000_000, domain.OrderSideSell, 200,
	)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	fill, err := domain.NewQuantity(book.Symbol(), 300)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.ValidateOrderFill(order.ID(), fill); !errors.Is(err, domain.ErrOrderOverfill) {
		t.Fatalf("ValidateOrderFill() error = %v, want %v", err, domain.ErrOrderOverfill)
	}
	if err := book.ApplyOrderFill(order.ID(), fill); !errors.Is(err, domain.ErrOrderOverfill) {
		t.Fatalf("ApplyOrderFill() error = %v, want %v", err, domain.ErrOrderOverfill)
	}
	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("order should remain in book")
	}
	if snapshot.FilledUnits != 0 {
		t.Errorf("FilledUnits = %d, want 0", snapshot.FilledUnits)
	}
	if snapshot.Status != domain.OrderStatusOpen {
		t.Errorf("Status = %v, want OPEN", snapshot.Status)
	}
}

func TestOrderBookRejectsFillForUnknownOrder(t *testing.T) {
	book := newTestOrderBook(t)
	fill, err := domain.NewQuantity(book.Symbol(), 100)
	if err != nil {
		t.Fatal(err)
	}
	err = book.ValidateOrderFill(domain.OrderID(999999999), fill)
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("ValidateOrderFill() error = %v, want %v", err, ErrOrderNotFound)
	}
	err = book.ApplyOrderFill(domain.OrderID(999999999), fill)
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("ApplyOrderFill() error = %v, want %v", err, ErrOrderNotFound)
	}
}

func TestOrderBookApplyMatchIsAllOrNothing(t *testing.T) {
	book := newTestOrderBook(t)
	symbol := book.Symbol()
	first := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	second := newOrderBookTestOrder(t, symbol, 61_000_000_000, domain.OrderSideSell)
	for _, order := range []*domain.Order{first, second} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	before, err := book.OpposingOrderSnapshots(domain.OrderSideBuy)
	if err != nil {
		t.Fatal(err)
	}
	full := first.Quantity()
	good := Fill{OrderID: first.ID(), Quantity: full}
	resting := newOrderBookTestOrder(t, symbol, 59_000_000_000, domain.OrderSideBuy)
	invalid := *resting
	if err := invalid.Cancel(); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		fills   []Fill
		resting *domain.Order
		want    error
	}{
		"unknown second maker": {[]Fill{good, {OrderID: 999_999_999, Quantity: full}}, resting, ErrOrderNotFound},
		"invalid second fill":  {[]Fill{good, {OrderID: second.ID()}}, resting, domain.ErrInvalidOrderFill},
		"duplicate maker":      {[]Fill{good, good}, resting, ErrDuplicateFill},
		"invalid resting":      {[]Fill{good}, &invalid, ErrInvalidRestingStatus},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := book.ApplyMatch(tc.fills, tc.resting); !errors.Is(err, tc.want) {
				t.Fatalf("ApplyMatch() error = %v, want %v", err, tc.want)
			}
			after, err := book.OpposingOrderSnapshots(domain.OrderSideBuy)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(before, after) {
				t.Errorf("book changed: before %+v, after %+v", before, after)
			}
			if _, ok := book.BestBid(); ok {
				t.Error("resting order must not be added")
			}
		})
	}
}

func TestOrderBookWalkOpposingOrdersStopsEarly(t *testing.T) {
	book := newTestOrderBook(t)
	for _, price := range []int64{60_000_000_000, 61_000_000_000} {
		if err := book.AddOrder(newOrderBookTestOrder(t, book.Symbol(), price, domain.OrderSideSell)); err != nil {
			t.Fatal(err)
		}
	}
	visited := 0
	err := book.WalkOpposingOrders(domain.OrderSideBuy, func(OrderSnapshot) (bool, error) {
		visited++
		return false, nil
	})
	if err != nil || visited != 1 {
		t.Errorf("visited = %d, error = %v, want 1 visit and no error", visited, err)
	}
}
