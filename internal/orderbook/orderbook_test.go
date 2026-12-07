package orderbook

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func newOrderBookTestSymbol(t *testing.T) domain.Symbol {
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
	return symbol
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
		t.Error("OrderBook has incorrect symbol")
	}
	if book.bids == nil || len(book.bids) != 0 {
		t.Error("OrderBook bids should be initialized and empty")
	}
	if book.asks == nil || len(book.asks) != 0 {
		t.Error("OrderBook asks should be initialized and empty")
	}
	if book.bidLevels == nil {
		t.Error("OrderBook bidLevels map is nil")
	}
	if book.askLevels == nil {
		t.Error("OrderBook askLevels map is nil")
	}
}

func TestNewOrderBookRejectsInvalidSymbol(t *testing.T) {
	var invalidSymbol domain.Symbol
	book, err := NewOrderBook(invalidSymbol)
	if err == nil {
		t.Fatal("NewOrderBook() expected an error for invalid symbol")
	}
	if book != nil {
		t.Error("NewOrderBook() should return nil for invalid symbol")
	}
}

func TestOrderBookSymbol(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	got := book.Symbol()
	if got != symbol {
		t.Errorf("Symbol() = %v, want %v", got, symbol)
	}
}

func TestOrderBookBestBidEmpty(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	price, ok := book.BestBid()
	if ok {
		t.Error("BestBid() should return false for an empty bid side")
	}
	if price != (domain.Price{}) {
		t.Error("BestBid() should return a zero-value price for an empty bid side")
	}
}

func TestOrderBookBestAskEmpty(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	price, ok := book.BestAsk()
	if ok {
		t.Error("BestAsk() should return false for an empty ask side")
	}
	if price != (domain.Price{}) {
		t.Error("BestAsk() should return a zero-value price for an empty ask side")
	}
}

func newOrderBookTestOrder(
	t *testing.T,
	symbol domain.Symbol,
	priceUnits int64,
	side domain.OrderSide,
) *domain.Order {
	t.Helper()
	price, err := domain.NewPrice(symbol, priceUnits)
	if err != nil {
		t.Fatal(err)
	}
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

func TestOrderBookAddBuyOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatalf("AddOrder() error = %v", err)
	}
	if len(book.bids) != 1 {
		t.Fatalf("bid levels = %d, want 1", len(book.bids))
	}
	if len(book.asks) != 0 {
		t.Errorf("ask levels = %d, want 0", len(book.asks))
	}
	bestBid, ok := book.BestBid()
	if !ok {
		t.Fatal("BestBid() did not find the inserted bid")
	}
	if bestBid.Units() != 60_000_000_000 {
		t.Errorf("BestBid() = %d, want %d",
			bestBid.Units(), int64(60_000_000_000))
	}
}

func TestOrderBookAddSellOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	if err := book.AddOrder(order); err != nil {
		t.Fatalf("AddOrder() error = %v", err)
	}
	if len(book.asks) != 1 {
		t.Fatalf("ask levels = %d, want 1", len(book.asks))
	}
	if len(book.bids) != 0 {
		t.Errorf("bid levels = %d, want 0", len(book.bids))
	}
	bestAsk, ok := book.BestAsk()
	if !ok {
		t.Fatal("BestAsk() did not find the inserted ask")
	}
	if bestAsk.Units() != 60_100_000_000 {
		t.Errorf("BestAsk() = %d, want %d", bestAsk.Units(), int64(60_100_000_000))
	}
}

func TestOrderBookMaintainsBidPricePriority(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	prices := []int64{
		59_800_000_000,
		60_000_000_000,
		59_900_000_000,
	}
	for _, price := range prices {
		order := newOrderBookTestOrder(t, symbol, price, domain.OrderSideBuy)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	expected := []int64{
		60_000_000_000,
		59_900_000_000,
		59_800_000_000,
	}
	for i, level := range book.bids {
		if got := level.Price().Units(); got != expected[i] {
			t.Errorf("bid level %d = %d, want %d", i, got, expected[i])
		}
	}
}

func TestOrderBookMaintainsAskPricePriority(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	prices := []int64{
		60_300_000_000,
		60_100_000_000,
		60_200_000_000,
	}
	for _, price := range prices {
		order := newOrderBookTestOrder(t, symbol, price, domain.OrderSideSell)
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	expected := []int64{
		60_100_000_000,
		60_200_000_000,
		60_300_000_000,
	}
	for i, level := range book.asks {
		if got := level.Price().Units(); got != expected[i] {
			t.Errorf("ask level %d = %d, want %d", i, got, expected[i])
		}
	}
}

func TestOrderBookReusesBidPriceLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	orderA := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	orderB := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	orderC := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	if len(book.bids) != 1 {
		t.Fatalf("bid levels = %d, want 1", len(book.bids))
	}
	level := book.bidLevels[60_000_000_000]
	if level == nil {
		t.Fatal("expected existing bid price level")
	}
	if got := level.OrderCount(); got != 3 {
		t.Errorf("OrderCount() = %d, want 3", got)
	}
	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find an order")
	}
	if first != orderA {
		t.Error("first order should be the earliest inserted order")
	}
}

func TestOrderBookReusesAskPriceLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	orderA := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	orderB := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	orderC := newOrderBookTestOrder(t, symbol, 60_100_000_000, domain.OrderSideSell)
	for _, order := range []*domain.Order{orderA, orderB, orderC} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	if len(book.asks) != 1 {
		t.Fatalf("ask levels = %d, want 1", len(book.asks))
	}
	level := book.askLevels[60_100_000_000]
	if level == nil {
		t.Fatal("expected existing ask price level")
	}
	if got := level.OrderCount(); got != 3 {
		t.Errorf("OrderCount() = %d, want 3", got)
	}
	first, ok := level.FirstOrder()
	if !ok {
		t.Fatal("FirstOrder() did not find an order")
	}
	if first != orderA {
		t.Error("first order should be the earliest inserted order")
	}
}

func TestOrderBookAddOrderRejectsNil(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	err = book.AddOrder(nil)
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("AddOrder(nil) error = %v, want %v", err, ErrNilOrder)
	}
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting nil order")
	}
}

func TestOrderBookRejectsDifferentSymbol(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	eth, err := domain.NewAsset("ETH", "Ethereum", 8)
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
	order := newOrderBookTestOrder(t, otherSymbol, 60_000_000_000, domain.OrderSideBuy)
	err = book.AddOrder(order)
	if !errors.Is(err, ErrOrderSymbolMismatch) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrOrderSymbolMismatch)
	}
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting different symbol")
	}
}

func TestOrderBookRejectsMarketOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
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
	err = book.AddOrder(&order)
	if !errors.Is(err, ErrInvalidOrderType) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidOrderType)
	}
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting market order")
	}
}

func TestOrderBookRejectsNewOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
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
	if order.Status() != domain.OrderStatusNew {
		t.Fatalf("initial status = %v, want NEW", order.Status())
	}
	err = book.AddOrder(&order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting NEW order")
	}
}

func TestOrderBookRejectsFilledOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	remaining, err := domain.NewQuantity(symbol, order.RemainingQuantity())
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
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting FILLED order")
	}
}

func TestOrderBookRejectsCancelledOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := order.Cancel(); err != nil {
		t.Fatal(err)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Fatalf("status = %v, want CANCELLED", order.Status())
	}
	err = book.AddOrder(order)
	if !errors.Is(err, ErrInvalidRestingStatus) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrInvalidRestingStatus)
	}
	if len(book.bids) != 0 || len(book.asks) != 0 {
		t.Error("order book should remain empty after rejecting CANCELLED order")
	}
}

func TestOrderBookIndexesBuyOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}

	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)

	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}

	indexedOrder, exists := book.orders[order.ID()]
	if !exists {
		t.Fatal("buy order was not added to global order index")
	}

	if indexedOrder != order {
		t.Error("indexed buy order pointer does not match inserted order")
	}
}

func TestOrderBookGetOrderSnapshot(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatal("GetOrderSnapshot() did not find the order")
	}
	if snapshot.ID != order.ID() {
		t.Error("snapshot has incorrect order ID")
	}
	if snapshot.AccountID != order.AccountID() {
		t.Error("snapshot has incorrect account ID")
	}
	if snapshot.Symbol != order.Symbol() {
		t.Error("snapshot has incorrect symbol")
	}
	if snapshot.Side != order.Side() {
		t.Error("snapshot has incorrect side")
	}
	if snapshot.Type != order.Type() {
		t.Error("snapshot has incorrect order type")
	}
	if !snapshot.HasPrice || snapshot.Price.Units() != 60_000_000_000 {
		t.Error("snapshot has incorrect price")
	}
	if snapshot.Quantity.Units() != order.Quantity().Units() {
		t.Error("snapshot has incorrect quantity")
	}
	if snapshot.Status != domain.OrderStatusOpen {
		t.Error("snapshot has incorrect status")
	}
	snapshot.Status = domain.OrderStatusCancelled
	if order.Status() != domain.OrderStatusOpen {
		t.Error("modifying snapshot changed the original order")
	}
}

func TestOrderBookGetOrderSnapshotNotFound(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, exists := book.GetOrderSnapshot(domain.OrderID{})
	if exists {
		t.Error("GetOrderSnapshot() found a nonexistent order")
	}
	if snapshot != (OrderSnapshot{}) {
		t.Error("GetOrderSnapshot() should return an empty snapshot")
	}
}

func TestOrderBookIndexesSellOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	indexedOrder, exists := book.orders[order.ID()]
	if !exists {
		t.Fatal("sell order was not added to global order index")
	}
	if indexedOrder != order {
		t.Error("indexed sell order pointer does not match inserted order")
	}
}

func TestOrderBookRejectsDuplicateOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	err = book.AddOrder(order)
	if !errors.Is(err, ErrDuplicateOrder) {
		t.Errorf("AddOrder() error = %v, want %v", err, ErrDuplicateOrder)
	}
	if len(book.orders) != 1 {
		t.Errorf("global order index size = %d, want 1", len(book.orders))
	}
	if book.bids[0].OrderCount() != 1 {
		t.Errorf("bid order count = %d, want 1", book.bids[0].OrderCount())
	}
}

func TestOrderBookRemoveBidLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	book.removeBidLevel(60_000_000_000)
	if len(book.bids) != 0 {
		t.Errorf("bid levels = %d, want 0", len(book.bids))
	}
	if _, exists := book.bidLevels[60_000_000_000]; exists {
		t.Error("bid level still exists in price-level map")
	}
}

func TestOrderBookRemoveAskLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	book.removeAskLevel(60_000_000_000)
	if len(book.asks) != 0 {
		t.Errorf("ask levels = %d, want 0", len(book.asks))
	}
	if _, exists := book.askLevels[60_000_000_000]; exists {
		t.Error("ask level still exists in price-level map")
	}
}

func TestOrderBookCancelBuyOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Errorf("order status = %v, want CANCELLED", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order still exists in global index")
	}
	if len(book.bids) != 0 {
		t.Errorf("bid levels = %d, want 0", len(book.bids))
	}
	if len(book.bidLevels) != 0 {
		t.Errorf("bid price map size = %d, want 0", len(book.bidLevels))
	}
}

func TestOrderBookCancelBuyOrderKeepsNonEmptyPriceLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	first := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	second := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(first); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(second); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(first.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if len(book.bids) != 1 {
		t.Fatalf("bid levels = %d, want 1", len(book.bids))
	}
	if len(book.bidLevels) != 1 {
		t.Fatalf("bid price map size = %d, want 1", len(book.bidLevels))
	}
	if book.bids[0].OrderCount() != 1 {
		t.Errorf("remaining orders = %d, want 1", book.bids[0].OrderCount())
	}
	if next, ok := book.bids[0].FirstOrder(); !ok || next != second {
		t.Error("second order should remain in the price level")
	}
}

func TestOrderBookCancelBestBidPromotesNextLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	bestOrder := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	nextOrder := newOrderBookTestOrder(t, symbol, 59_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(bestOrder); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(nextOrder); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(bestOrder.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	bestBid, exists := book.BestBid()
	if !exists {
		t.Fatal("BestBid() returned no bid")
	}
	if bestBid.Units() != 59_000_000_000 {
		t.Errorf("BestBid() = %d, want %d", bestBid.Units(), 59_000_000_000)
	}
}

func TestOrderBookCancelBestAskPromotesNextLevel(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	bestOrder := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	nextOrder := newOrderBookTestOrder(t, symbol, 61_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(bestOrder); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(nextOrder); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(bestOrder.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	bestAsk, exists := book.BestAsk()
	if !exists {
		t.Fatal("BestAsk() returned no ask")
	}
	if bestAsk.Units() != 61_000_000_000 {
		t.Errorf("BestAsk() = %d, want %d", bestAsk.Units(), 61_000_000_000)
	}
}

func TestOrderBookCancelSellOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideSell)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Errorf("order status = %v, want CANCELLED", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order still exists in global index")
	}
	if len(book.asks) != 0 {
		t.Errorf("ask levels = %d, want 0", len(book.asks))
	}
	if len(book.askLevels) != 0 {
		t.Errorf("ask price map size = %d, want 0", len(book.askLevels))
	}
}

func TestOrderBookCancelOrderNotFound(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	err = book.CancelOrder(domain.OrderID{})
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("CancelOrder() error = %v, want %v", err, ErrOrderNotFound)
	}
	if len(book.orders) != 0 {
		t.Error("order book should remain unchanged")
	}
}

func TestOrderBookCancelOrderTwice(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	order := newOrderBookTestOrder(t, symbol, 60_000_000_000, domain.OrderSideBuy)
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatal(err)
	}
	err = book.CancelOrder(order.ID())
	if !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("second CancelOrder() error = %v, want %v", err, ErrOrderNotFound)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Error("order status should remain CANCELLED")
	}
}

func TestOrderBookCancelPartiallyFilledOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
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
	if err := book.AddOrder(&order); err != nil {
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
	if order.RemainingQuantity() != 100 {
		t.Fatalf("remaining quantity = %d, want 100", order.RemainingQuantity())
	}
	if err := book.CancelOrder(order.ID()); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Errorf("status = %v, want CANCELLED", order.Status())
	}
	if order.FilledUnits() != 100 {
		t.Errorf("filled units = %d, want 100", order.FilledUnits())
	}
	if order.RemainingQuantity() != 100 {
		t.Errorf("remaining quantity = %d, want 100", order.RemainingQuantity())
	}
	if len(book.bids) != 0 {
		t.Error("empty bid level should have been removed")
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("cancelled order still exists in global index")
	}
}

func TestOrderBookBestOpposingOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	firstAsk := newOrderBookTestOrder(
		t, symbol, 61_000_000_000, domain.OrderSideSell,
	)
	secondAsk := newOrderBookTestOrder(
		t, symbol, 60_000_000_000, domain.OrderSideSell,
	)
	oldestAtBestPrice := newOrderBookTestOrder(
		t, symbol, 60_000_000_000, domain.OrderSideSell,
	)
	for _, order := range []*domain.Order{
		firstAsk, secondAsk, oldestAtBestPrice,
	} {
		if err := book.AddOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	best, ok := book.BestOpposingOrder(domain.OrderSideBuy)
	if !ok {
		t.Fatal("BestOpposingOrder() did not find an ask")
	}
	if best != secondAsk {
		t.Error("expected the oldest order at the best ask price")
	}
}

func TestOrderBookRemoveFilledBuyOrder(t *testing.T) {
	symbol := newOrderBookTestSymbol(t)
	book, err := NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}

	order := newOrderBookTestOrder(
		t, symbol, 60_000_000_000, domain.OrderSideBuy,
	)

	remaining, err := domain.NewQuantity(
		symbol, order.RemainingQuantity(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := order.ApplyFill(remaining); err != nil {
		t.Fatal(err)
	}

	if order.Status() != domain.OrderStatusFilled {
		t.Fatalf("status = %v, want FILLED", order.Status())
	}

	if err := book.AddOrder(order); err == nil {
		t.Fatal("AddOrder() should reject a filled order")
	}

	// Add the order before filling it, as a real resting order would be.
	restingOrder := newOrderBookTestOrder(
		t, symbol, 61_000_000_000, domain.OrderSideBuy,
	)
	if err := book.AddOrder(restingOrder); err != nil {
		t.Fatal(err)
	}

	fill, err := domain.NewQuantity(
		symbol, restingOrder.RemainingQuantity(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := restingOrder.ApplyFill(fill); err != nil {
		t.Fatal(err)
	}
	if err := book.RemoveFilledOrder(restingOrder.ID()); err != nil {
		t.Fatalf("RemoveFilledOrder() error = %v", err)
	}
	if restingOrder.Status() != domain.OrderStatusFilled {
		t.Errorf("status = %v, want FILLED", restingOrder.Status())
	}
	if _, exists := book.GetOrderSnapshot(restingOrder.ID()); exists {
		t.Error("filled order still exists in order index")
	}

	if len(book.bids) != 0 {
		t.Errorf("bid levels = %d, want 0", len(book.bids))
	}
	if len(book.bidLevels) != 0 {
		t.Errorf("bid price map size = %d, want 0", len(book.bidLevels))
	}
}
