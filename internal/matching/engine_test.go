package matching

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var matchingTestOrderID int64 = 3000
var matchingTestTradeID int64 = 30_000
var matchingTestSequence int64 = 1
var matchingTestAccountID int64 = 100

var matchingTestTime = time.Date(
	2026, time.December, 9,
	10, 30, 0, 0,
	time.UTC,
)

func newMatchingTestSetup(t *testing.T) (
	domain.Symbol,
	*orderbook.OrderBook,
	domain.AccountID,
	domain.AccountID,
) {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 5)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbol(
		"BTC-USDT",
		base,
		quote,
		1000,
		100,
	)
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	account1 := domain.AccountID(atomic.AddInt64(&matchingTestAccountID, 1))
	account2 := domain.AccountID(atomic.AddInt64(&matchingTestAccountID, 1))
	return symbol, book, account1, account2
}

func newMatchingTestOrder(
	t *testing.T,
	symbol domain.Symbol,
	accountID domain.AccountID,
	side domain.OrderSide,
	orderType domain.OrderType,
	priceUnits int64,
	quantityUnits int64,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&matchingTestOrderID, 1)
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	var price *domain.Price
	if orderType == domain.OrderTypeLimit {
		value, err := domain.NewPrice(symbol, priceUnits)
		if err != nil {
			t.Fatal(err)
		}
		price = &value
	}
	tif := domain.TimeInForceGTC
	if orderType == domain.OrderTypeMarket {
		tif = domain.TimeInForceIOC
	}
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("matching-client-%d", id),
		accountID,
		symbol,
		side,
		orderType,
		tif,
		price,
		quantity,
		false,
		id,
		matchingTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func newMatchingTestExecution() ExecutionMetadata {
	tradeID := atomic.AddInt64(&matchingTestTradeID, 1)
	sequence := atomic.AddInt64(&matchingTestSequence, 1)
	return ExecutionMetadata{
		FirstTradeID: domain.TradeID(tradeID),
		Sequence:     sequence,
		ExecutedAt:   matchingTestTime,
		TakerFee:     0,
		MakerFee:     0,
	}
}

func processMatchingOrder(
	t *testing.T,
	engine *Engine,
	order *domain.Order,
) []domain.Trade {
	t.Helper()
	trades, err := engine.Process(order, newMatchingTestExecution())
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if err := engine.book.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
	return trades
}

func addRestingOrder(
	t *testing.T,
	book *orderbook.OrderBook,
	order *domain.Order,
) {
	t.Helper()
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	if err := book.AddOrder(order); err != nil {
		t.Fatal(err)
	}
}

func newMatchingTestEngine(t *testing.T, book *orderbook.OrderBook) *Engine {
	t.Helper()
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestNewEngine(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	if engine == nil {
		t.Fatal("NewEngine() returned nil")
	}
}

func TestNewEngineRejectsNilBook(t *testing.T) {
	engine, err := NewEngine(nil)
	if err == nil {
		t.Fatal("expected error for nil order book")
	}
	if engine != nil {
		t.Error("expected nil engine")
	}
	if !errors.Is(err, ErrNilOrderBook) {
		t.Errorf("error = %v, want %v", err, ErrNilOrderBook)
	}
}

func TestEngineMatchesAtMakerPrice(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		61_000_000_000,
		1000,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if got := trades[0].Price().Units(); got != 60_000_000_000 {
		t.Errorf("trade price = %d, want maker price 60000000000", got)
	}
	if got := trades[0].Quantity().Units(); got != 1000 {
		t.Errorf("trade quantity = %d, want 1000", got)
	}
	if trades[0].MakerOrderID() != maker.ID() {
		t.Error("trade has incorrect maker order ID")
	}
	if trades[0].TakerOrderID() != taker.ID() {
		t.Error("trade has incorrect taker order ID")
	}
	if trades[0].TakerSide() != domain.OrderSideBuy {
		t.Error("trade has incorrect taker side")
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); exists {
		t.Error("filled maker remains in order book")
	}
	if _, exists := book.BestAsk(); exists {
		t.Error("ask side should be empty")
	}
}

func TestEnginePartiallyFillsMaker(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	snapshot, exists := book.GetOrderSnapshot(maker.ID())
	if !exists {
		t.Fatal("partially filled maker should remain in book")
	}
	if snapshot.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("maker status = %v, want PARTIALLY_FILLED", snapshot.Status)
	}
	if snapshot.RemainingQuantity != 600 {
		t.Errorf("maker remaining = %d, want 600", snapshot.RemainingQuantity)
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); !exists {
		t.Error("partially filled maker should remain in book")
	}
}

func TestEngineRestsUnmatchedLimitOrder(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	order := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	trades := processMatchingOrder(t, engine, order)
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("order status = %v, want OPEN", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); !exists {
		t.Error("unmatched limit order was not added to book")
	}
}

func TestEngineCancelsUnfilledMarketOrder(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	order := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeMarket,
		0,
		1000,
	)
	trades := processMatchingOrder(t, engine, order)
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Errorf("order status = %v, want CANCELLED", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("market order should never rest in book")
	}
}

func TestEngineMarketOrderConsumesMultiplePriceLevels(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2 := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	makerAccount3 := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	asks := []struct {
		accountID domain.AccountID
		price     int64
	}{
		{makerAccount3, 62_000_000_000},
		{makerAccount2, 61_000_000_000},
		{makerAccount1, 60_000_000_000},
	}
	for _, ask := range asks {
		maker := newMatchingTestOrder(
			t, symbol, ask.accountID,
			domain.OrderSideSell,
			domain.OrderTypeLimit,
			ask.price,
			500,
		)
		addRestingOrder(t, book, maker)
	}
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeMarket,
		0,
		1500,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 3 {
		t.Fatalf("trade count = %d, want 3", len(trades))
	}
	expectedPrices := []int64{
		60_000_000_000,
		61_000_000_000,
		62_000_000_000,
	}
	for i, trade := range trades {
		if got := trade.Price().Units(); got != expectedPrices[i] {
			t.Errorf("trade %d price = %d, want %d", i, got, expectedPrices[i])
		}
		if got := trade.Quantity().Units(); got != 500 {
			t.Errorf("trade %d quantity = %d, want 500", i, got)
		}
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("market order status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.BestAsk(); exists {
		t.Error("all ask liquidity should have been consumed")
	}
	if _, exists := book.GetOrderSnapshot(taker.ID()); exists {
		t.Error("market order should never rest in book")
	}
}

func TestEngineCancelsPartiallyFilledMarketOrderRemainder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeMarket,
		0,
		1000,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if trades[0].Quantity().Units() != 400 {
		t.Errorf("trade quantity = %d, want 400", trades[0].Quantity().Units())
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("taker status = %v, want CANCELLED", taker.Status())
	}
	if taker.RemainingQuantity() != 600 {
		t.Errorf("remaining quantity = %d, want 600", taker.RemainingQuantity())
	}
	if _, exists := book.GetOrderSnapshot(taker.ID()); exists {
		t.Error("market remainder must not rest in book")
	}
}

func TestEngineIOCOrderCancelsRemainder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	id := taker.ID()
	clientID := taker.ClientOrderID()
	price, _ := taker.Price()
	quantity := taker.Quantity()
	iocOrder, err := domain.NewOrder(
		id,
		clientID,
		taker.AccountID(),
		symbol,
		taker.Side(),
		domain.OrderTypeLimit,
		domain.TimeInForceIOC,
		&price,
		quantity,
		false,
		taker.SequenceCreated(),
		taker.CreatedAt(),
	)
	if err != nil {
		t.Fatal(err)
	}
	trades := processMatchingOrder(t, engine, &iocOrder)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if iocOrder.Status() != domain.OrderStatusCancelled {
		t.Errorf("IOC status = %v, want CANCELLED", iocOrder.Status())
	}
	if iocOrder.RemainingQuantity() != 600 {
		t.Errorf("IOC remaining = %d, want 600", iocOrder.RemainingQuantity())
	}
	if _, exists := book.GetOrderSnapshot(iocOrder.ID()); exists {
		t.Error("IOC remainder must not rest in book")
	}
}

func TestEnginePreventsSelfTrade(t *testing.T) {
	symbol, book, account, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	_, err := engine.Process(taker, newMatchingTestExecution())
	if !errors.Is(err, ErrSelfTrade) {
		t.Errorf("Process() error = %v, want %v", err, ErrSelfTrade)
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("taker status = %v, want CANCELLED", taker.Status())
	}
	if resting(t, book, maker).Status != domain.OrderStatusOpen {
		t.Errorf("maker status = %v, want OPEN", resting(t, book, maker).Status)
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); !exists {
		t.Error("maker order should remain in book")
	}
}

func TestEngineDoesNotCancelNonCrossingSameAccountOrder(t *testing.T) {
	symbol, book, account, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		59_000_000_000,
		1000,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 0 {
		t.Fatalf("trade count = %d, want 0", len(trades))
	}
	if taker.Status() != domain.OrderStatusOpen {
		t.Errorf("taker status = %v, want OPEN", taker.Status())
	}
	if resting(t, book, maker).Status != domain.OrderStatusOpen {
		t.Errorf("maker status = %v, want OPEN", resting(t, book, maker).Status)
	}
	if _, exists := book.GetOrderSnapshot(taker.ID()); !exists {
		t.Error("non-crossing incoming order should rest in book")
	}
}

func TestEnginePreventsSelfTradeAfterEarlierExecution(t *testing.T) {
	symbol, book, externalMakerAccount, takerAccount := newMatchingTestSetup(t)
	selfMaker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		61_000_000_000,
		500,
	)
	addRestingOrder(t, book, selfMaker)
	externalMaker := newMatchingTestOrder(
		t, symbol, externalMakerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		500,
	)
	addRestingOrder(t, book, externalMaker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		61_000_000_000,
		1000,
	)
	_, err := engine.Process(taker, newMatchingTestExecution())
	if !errors.Is(err, ErrSelfTrade) {
		t.Errorf("Process() error = %v, want %v", err, ErrSelfTrade)
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("taker status = %v, want CANCELLED", taker.Status())
	}
	if taker.RemainingQuantity() != 500 {
		t.Errorf("taker remaining = %d, want 500", taker.RemainingQuantity())
	}
	if resting(t, book, selfMaker).Status != domain.OrderStatusOpen {
		t.Errorf("self maker status = %v, want OPEN", resting(t, book, selfMaker).Status)
	}
	if _, exists := book.GetOrderSnapshot(selfMaker.ID()); !exists {
		t.Error("self maker should remain in book")
	}
}

func TestEngineMatchesMultiplePriceLevels(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2 := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	higherAsk := newMatchingTestOrder(
		t, symbol, makerAccount2,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		61_000_000_000,
		1000,
	)
	addRestingOrder(t, book, higherAsk)
	lowerAsk := newMatchingTestOrder(
		t, symbol, makerAccount1,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, lowerAsk)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		61_000_000_000,
		1500,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != lowerAsk.ID() {
		t.Error("first trade should execute against lower-priced ask")
	}
	if trades[1].MakerOrderID() != higherAsk.ID() {
		t.Error("second trade should execute against higher-priced ask")
	}
	if trades[0].Price().Units() != 60_000_000_000 {
		t.Error("first trade has incorrect execution price")
	}
	if trades[1].Price().Units() != 61_000_000_000 {
		t.Error("second trade has incorrect execution price")
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	snapshot, exists := book.GetOrderSnapshot(higherAsk.ID())
	if !exists {
		t.Fatal("partially filled higher ask should remain in book")
	}
	if snapshot.RemainingQuantity != 500 {
		t.Errorf("higher ask remaining = %d, want 500", snapshot.RemainingQuantity)
	}
	if snapshot.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("higher ask status = %v, want PARTIALLY_FILLED", snapshot.Status)
	}
}

func TestEnginePreservesFIFOAtSamePrice(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2 := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	firstMaker := newMatchingTestOrder(
		t, symbol, makerAccount1,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		500,
	)
	addRestingOrder(t, book, firstMaker)
	secondMaker := newMatchingTestOrder(
		t, symbol, makerAccount2,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		500,
	)
	addRestingOrder(t, book, secondMaker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		700,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != firstMaker.ID() {
		t.Error("first trade should execute against oldest maker")
	}
	if trades[1].MakerOrderID() != secondMaker.ID() {
		t.Error("second trade should execute against newer maker")
	}
	if _, exists := book.GetOrderSnapshot(firstMaker.ID()); exists {
		t.Error("filled first maker should be removed from book")
	}
	secondSnapshot, exists := book.GetOrderSnapshot(secondMaker.ID())
	if !exists {
		t.Fatal("partially filled second maker should remain in book")
	}
	if secondSnapshot.Status != domain.OrderStatusPartiallyFilled {
		t.Errorf("second maker status = %v, want PARTIALLY_FILLED", secondSnapshot.Status)
	}
	if secondSnapshot.RemainingQuantity != 300 {
		t.Errorf("second maker remaining = %d, want 300", secondSnapshot.RemainingQuantity)
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
}

func TestEngineMatchesAgainstPreviouslyPartiallyFilledMaker(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	firstTaker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	processMatchingOrder(t, engine, firstTaker)
	secondAccount := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	secondTaker := newMatchingTestOrder(
		t, symbol, secondAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		600,
	)
	trades := processMatchingOrder(t, engine, secondTaker)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if trades[0].MakerOrderID() != maker.ID() {
		t.Error("trade should execute against partially filled maker")
	}
	if secondTaker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", secondTaker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); exists {
		t.Error("filled maker should be removed from book")
	}
}

func TestEngineRestsRemainingPartiallyFilledLimitOrder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if taker.Status() != domain.OrderStatusPartiallyFilled {
		t.Errorf("taker status = %v, want PARTIALLY_FILLED", taker.Status())
	}
	if taker.RemainingQuantity() != 600 {
		t.Errorf("taker remaining = %d, want 600", taker.RemainingQuantity())
	}
	snapshot, exists := book.GetOrderSnapshot(taker.ID())
	if !exists {
		t.Fatal("remaining limit order should rest in book")
	}
	if snapshot.RemainingQuantity != 600 {
		t.Errorf("book remaining quantity = %d, want 600", snapshot.RemainingQuantity)
	}
}

func TestEngineSellMatchesHighestBidFirst(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2 := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	lowerBid := newMatchingTestOrder(
		t, symbol, makerAccount1,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, lowerBid)
	higherBid := newMatchingTestOrder(
		t, symbol, makerAccount2,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		61_000_000_000,
		1000,
	)
	addRestingOrder(t, book, higherBid)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1500,
	)
	trades := processMatchingOrder(t, engine, taker)
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != higherBid.ID() {
		t.Error("first trade should execute against highest bid")
	}
	if trades[1].MakerOrderID() != lowerBid.ID() {
		t.Error("second trade should execute against lower bid")
	}
	if trades[0].Price().Units() != 61_000_000_000 {
		t.Error("first trade has incorrect price")
	}
	if trades[1].Price().Units() != 60_000_000_000 {
		t.Error("second trade has incorrect price")
	}
	snapshot, exists := book.GetOrderSnapshot(lowerBid.ID())
	if !exists {
		t.Fatal("lower bid should remain in book")
	}
	if snapshot.RemainingQuantity != 500 {
		t.Errorf("lower bid remaining = %d, want 500", snapshot.RemainingQuantity)
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
}

func TestEngineRejectsCrossingPostOnlyOrder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	id := atomic.AddInt64(&matchingTestOrderID, 1)
	price, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	postOnlyOrder, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("matching-client-%d", id),
		takerAccount,
		symbol,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		true,
		id,
		matchingTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Process(&postOnlyOrder, newMatchingTestExecution())
	if !errors.Is(err, ErrPostOnlyWouldTrade) {
		t.Errorf("Process() error = %v, want %v", err, ErrPostOnlyWouldTrade)
	}
	if postOnlyOrder.Status() != domain.OrderStatusNew {
		t.Error("rejected post-only order should remain NEW")
	}
	if resting(t, book, maker).Status != domain.OrderStatusOpen {
		t.Error("maker should remain unchanged")
	}
}

func TestEngineRejectsNilIncomingOrder(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	_, err := engine.Process(nil, newMatchingTestExecution())
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("Process(nil) error = %v, want %v", err, ErrNilOrder)
	}
}

func TestEngineRejectsInvalidExecutionMetadata(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	order := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	_, err := engine.Process(order, ExecutionMetadata{})
	if !errors.Is(err, ErrInvalidExecution) {
		t.Errorf("Process() error = %v, want invalid execution metadata", err)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Error("invalid execution metadata must not mutate incoming order")
	}
}

func TestEngineRejectsInvalidTradeSequence(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	order := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	execution := newMatchingTestExecution()
	execution.Sequence = 0
	_, err := engine.Process(order, execution)
	if !errors.Is(err, ErrTradeSequence) {
		t.Errorf("Process() error = %v, want %v", err, ErrTradeSequence)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Error("invalid sequence must not mutate incoming order")
	}
}

func TestEngineRejectsNegativeFees(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	order := newMatchingTestOrder(
		t, symbol, account,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	execution := newMatchingTestExecution()
	execution.TakerFee = -1
	_, err := engine.Process(order, execution)
	if !errors.Is(err, ErrInvalidExecution) {
		t.Errorf("Process() error = %v, want invalid execution", err)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Error("invalid fee metadata must not mutate incoming order")
	}
}

func TestEngineRejectsDuplicateIncomingOrderIDBeforeMutation(t *testing.T) {
	symbol, book, makerAccount, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	price, _ := maker.Price()
	quantity, err := domain.NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := domain.NewOrder(
		maker.ID(),
		maker.ClientOrderID(),
		domain.AccountID(999),
		symbol,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceGTC,
		&price,
		quantity,
		false,
		maker.SequenceCreated()+1,
		matchingTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Process(&duplicate, newMatchingTestExecution())
	if err == nil {
		t.Fatal("expected duplicate order ID to be rejected")
	}
	if duplicate.Status() != domain.OrderStatusNew {
		t.Errorf("duplicate status = %v, want NEW", duplicate.Status())
	}
	if resting(t, book, maker).Status != domain.OrderStatusOpen {
		t.Errorf("existing maker status = %v, want OPEN", resting(t, book, maker).Status)
	}
	if resting(t, book, maker).RemainingQuantity != 1000 {
		t.Errorf("maker remaining = %d, want 1000", resting(t, book, maker).RemainingQuantity)
	}
}

func newMatchingTestOrderWithTIF(
	t *testing.T,
	symbol domain.Symbol,
	accountID domain.AccountID,
	side domain.OrderSide,
	orderType domain.OrderType,
	tif domain.TimeInForce,
	priceUnits int64,
	quantityUnits int64,
) *domain.Order {
	t.Helper()
	id := atomic.AddInt64(&matchingTestOrderID, 1)
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	var price *domain.Price
	if orderType == domain.OrderTypeLimit {
		value, err := domain.NewPrice(symbol, priceUnits)
		if err != nil {
			t.Fatal(err)
		}
		price = &value
	}
	order, err := domain.NewOrder(
		domain.OrderID(id),
		fmt.Sprintf("matching-client-%d", id),
		accountID,
		symbol,
		side,
		orderType,
		tif,
		price,
		quantity,
		false,
		id,
		matchingTestTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestEngineFOKDoesNotPartiallyExecuteBeforeSelfTrade(t *testing.T) {
	symbol, book, externalAccount, takerAccount := newMatchingTestSetup(t)
	externalMaker := newMatchingTestOrder(
		t, symbol, externalAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		500,
	)
	addRestingOrder(t, book, externalMaker)
	selfMaker := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		61_000_000_000,
		500,
	)
	addRestingOrder(t, book, selfMaker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrderWithTIF(
		t,
		symbol,
		takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceFOK,
		61_000_000_000,
		1000,
	)
	trades, err := engine.Process(taker, newMatchingTestExecution())
	if !errors.Is(err, ErrInsufficientLiquidity) {
		t.Fatalf("Process() error = %v, want %v", err, ErrInsufficientLiquidity)
	}
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if taker.Status() != domain.OrderStatusNew {
		t.Errorf("taker status = %v, want NEW", taker.Status())
	}
	if resting(t, book, externalMaker).RemainingQuantity != 500 {
		t.Errorf("external maker remaining = %d, want 500", resting(t, book, externalMaker).RemainingQuantity)
	}
	if resting(t, book, externalMaker).Status != domain.OrderStatusOpen {
		t.Errorf("external maker status = %v, want OPEN", resting(t, book, externalMaker).Status)
	}
	if resting(t, book, selfMaker).RemainingQuantity != 500 {
		t.Errorf("self maker remaining = %d, want 500", resting(t, book, selfMaker).RemainingQuantity)
	}
}

func TestEngineFOKExecutesWithSufficientLiquidity(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		1000,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrderWithTIF(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceFOK,
		60_000_000_000,
		1000,
	)
	trades, err := engine.Process(taker, newMatchingTestExecution())
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); exists {
		t.Error("filled maker should be removed from book")
	}
}

func TestEngineFOKRejectsInsufficientLiquidity(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(
		t, symbol, makerAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	addRestingOrder(t, book, maker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrderWithTIF(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceFOK,
		60_000_000_000,
		1000,
	)
	trades, err := engine.Process(taker, newMatchingTestExecution())
	if !errors.Is(err, ErrInsufficientLiquidity) {
		t.Fatalf("Process() error = %v, want %v", err, ErrInsufficientLiquidity)
	}
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if taker.Status() != domain.OrderStatusNew {
		t.Errorf("taker status = %v, want NEW", taker.Status())
	}
	if resting(t, book, maker).RemainingQuantity != 400 {
		t.Errorf("maker remaining = %d, want 400", resting(t, book, maker).RemainingQuantity)
	}
}

func TestEngineFOKMatchesMultiplePriceLevels(t *testing.T) {
	symbol, book, firstAccount, takerAccount := newMatchingTestSetup(t)
	secondAccount := domain.AccountID(
		atomic.AddInt64(&matchingTestAccountID, 1),
	)
	firstMaker := newMatchingTestOrder(
		t, symbol, firstAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		60_000_000_000,
		400,
	)
	addRestingOrder(t, book, firstMaker)
	secondMaker := newMatchingTestOrder(
		t, symbol, secondAccount,
		domain.OrderSideSell,
		domain.OrderTypeLimit,
		61_000_000_000,
		600,
	)
	addRestingOrder(t, book, secondMaker)
	engine := newMatchingTestEngine(t, book)
	taker := newMatchingTestOrderWithTIF(
		t, symbol, takerAccount,
		domain.OrderSideBuy,
		domain.OrderTypeLimit,
		domain.TimeInForceFOK,
		61_000_000_000,
		1000,
	)
	trades, err := engine.Process(taker, newMatchingTestExecution())
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != firstMaker.ID() {
		t.Error("first trade should execute against the lower-priced maker")
	}
	if trades[1].MakerOrderID() != secondMaker.ID() {
		t.Error("second trade should execute against the higher-priced maker")
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.GetOrderSnapshot(firstMaker.ID()); exists {
		t.Error("filled first maker should be removed from book")
	}
	if _, exists := book.GetOrderSnapshot(secondMaker.ID()); exists {
		t.Error("filled second maker should be removed from book")
	}
}

func TestEngineDoesNotPartiallyMutateBookWhenTradeIDOverflows(t *testing.T) {
	symbol, book, makerAccount1, makerAccount2 := newMatchingTestSetup(t)
	_, _, takerAccount, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	maker1 := newMatchingTestOrder(
		t, symbol, makerAccount1,
		domain.OrderSideSell, domain.OrderTypeLimit,
		100_000, 100,
	)
	maker2 := newMatchingTestOrder(
		t, symbol, makerAccount2,
		domain.OrderSideSell, domain.OrderTypeLimit,
		101_000, 100,
	)
	addRestingOrder(t, book, maker1)
	addRestingOrder(t, book, maker2)
	incoming := newMatchingTestOrder(
		t, symbol, takerAccount,
		domain.OrderSideBuy, domain.OrderTypeMarket,
		0, 200,
	)
	execution := newMatchingTestExecution()
	execution.FirstTradeID = domain.TradeID(1<<63 - 1)
	trades, err := engine.Process(incoming, execution)
	if !errors.Is(err, ErrTradeIDOverflow) {
		t.Fatalf("Process() error = %v, want %v", err, ErrTradeIDOverflow)
	}
	if len(trades) != 0 {
		t.Errorf("Process() returned %d trades, want 0", len(trades))
	}
	if incoming.FilledUnits() != 0 {
		t.Errorf("incoming filled units = %d, want 0", incoming.FilledUnits())
	}
	if incoming.Status() != domain.OrderStatusNew {
		t.Errorf("incoming status = %v, want NEW", incoming.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker1.ID()); !exists {
		t.Error("maker1 disappeared from the order book")
	}
	if _, exists := book.GetOrderSnapshot(maker2.ID()); !exists {
		t.Error("maker2 disappeared from the order book")
	}
	if resting(t, book, maker1).FilledUnits != 0 || resting(t, book, maker2).FilledUnits != 0 {
		t.Error("maker orders were mutated despite the failed operation")
	}
}

func TestEngineRejectsOrderWhenSymbolIsNotTrading(t *testing.T) {
	symbol, _, account, _ := newMatchingTestSetup(t)
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)

	for _, status := range []domain.SymbolStatus{domain.SymbolStatusHalted, domain.SymbolStatusDisabled} {
		haltedSymbol, err := domain.NewSymbolWithConfig(symbol.Code(), symbol.BaseAsset(), symbol.QuoteAsset(),
			symbol.TickSize(), symbol.LotSize(), domain.SymbolConfig{
				MinQuantity:  symbol.MinQuantity(),
				MaxQuantity:  symbol.MaxQuantity(),
				PriceBandBPS: symbol.PriceBandBPS(),
				Status:       status,
			})
		if err != nil {
			t.Fatal(err)
		}
		book, err := orderbook.NewOrderBook(haltedSymbol)
		if err != nil {
			t.Fatal(err)
		}
		engine := newMatchingTestEngine(t, book)

		trades, err := engine.Process(order, newMatchingTestExecution())
		if !errors.Is(err, domain.ErrSymbolNotTrading) {
			t.Errorf("status %v: error = %v, want %v", status, err, domain.ErrSymbolNotTrading)
		}
		if len(trades) != 0 {
			t.Errorf("status %v: trades = %d, want 0", status, len(trades))
		}
		if order.Status() != domain.OrderStatusNew {
			t.Errorf("status %v: order mutated to %v", status, order.Status())
		}
		if _, exists := book.GetOrderSnapshot(order.ID()); exists {
			t.Errorf("status %v: order was added to the book", status)
		}
	}
}

func newPriceBandTestSetup(t *testing.T, bps uint32) (domain.Symbol, *orderbook.OrderBook, domain.Price) {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 5)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbolWithConfig("BTC-USDT", base, quote, 1000, 100, domain.SymbolConfig{
		MinQuantity:  100,
		MaxQuantity:  1_000_000,
		PriceBandBPS: bps,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := domain.NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	return symbol, book, reference
}

func TestEngineAcceptsInclusivePriceBandBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		price int64
	}{
		{"lower boundary", 59_400_000_000},
		{"upper boundary", 60_600_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			symbol, book, reference := newPriceBandTestSetup(t, 100)
			_, _, account, _ := newMatchingTestSetup(t)
			order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, tt.price, 100)
			execution := newMatchingTestExecution()
			execution.ReferencePrice = &reference
			engine := newMatchingTestEngine(t, book)
			_, err := engine.Process(order, execution)
			if err != nil {
				t.Fatalf("Process() error = %v, want nil", err)
			}
			if order.Status() != domain.OrderStatusOpen {
				t.Errorf("status = %v, want OPEN", order.Status())
			}
			if _, exists := book.GetOrderSnapshot(order.ID()); !exists {
				t.Error("accepted order was not added to book")
			}
		})
	}
}

func TestEngineRejectsOrdersOutsidePriceBandWithoutMutation(t *testing.T) {
	tests := []struct {
		name  string
		price int64
	}{
		{"below lower boundary", 59_399_999_000},
		{"above upper boundary", 60_600_001_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			symbol, book, reference := newPriceBandTestSetup(t, 100)
			_, _, account, _ := newMatchingTestSetup(t)
			order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, tt.price, 100)
			execution := newMatchingTestExecution()
			execution.ReferencePrice = &reference
			engine := newMatchingTestEngine(t, book)
			trades, err := engine.Process(order, execution)
			if !errors.Is(err, ErrPriceOutsideBand) {
				t.Fatalf("Process() error = %v, want %v", err, ErrPriceOutsideBand)
			}
			if len(trades) != 0 {
				t.Errorf("trades = %d, want 0", len(trades))
			}
			if order.Status() != domain.OrderStatusNew {
				t.Errorf("order status = %v, want NEW", order.Status())
			}
			if _, exists := book.GetOrderSnapshot(order.ID()); exists {
				t.Error("rejected order was added to book")
			}
			if _, exists := book.BestBid(); exists {
				t.Error("book was mutated: unexpected best bid")
			}
		})
	}
}

func TestEngineRejectsMissingPriceBandReference(t *testing.T) {
	symbol, book, _ := newPriceBandTestSetup(t, 100)
	_, _, account, _ := newMatchingTestSetup(t)
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	engine := newMatchingTestEngine(t, book)
	_, err := engine.Process(order, newMatchingTestExecution())
	if !errors.Is(err, ErrInvalidPriceBandReference) {
		t.Errorf("Process() error = %v, want %v", err, ErrInvalidPriceBandReference)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Errorf("order status = %v, want NEW", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("order was added despite missing reference price")
	}
}

func TestEnginePriceBandDisabledWithoutReference(t *testing.T) {
	symbol, book, _ := newPriceBandTestSetup(t, 0)
	_, _, account, _ := newMatchingTestSetup(t)
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 70_000_000_000, 100)
	engine := newMatchingTestEngine(t, book)
	_, err := engine.Process(order, newMatchingTestExecution())
	if err != nil {
		t.Fatalf("Process() error = %v, want nil when price band is disabled", err)
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("order status = %v, want OPEN", order.Status())
	}
}

func TestEngineRejectsPriceBandReferenceFromDifferentSymbol(t *testing.T) {
	symbol, book, _ := newPriceBandTestSetup(t, 100)
	_, _, account, _ := newMatchingTestSetup(t)
	otherBase, err := domain.NewAsset("ETH", "Ethereum", 5)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := domain.NewSymbolWithConfig("ETH-USDT", otherBase, quote, 1000, 100, domain.SymbolConfig{
		MinQuantity:  100,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 100,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	reference, err := domain.NewPrice(otherSymbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	execution := newMatchingTestExecution()
	execution.ReferencePrice = &reference
	engine := newMatchingTestEngine(t, book)
	_, err = engine.Process(order, execution)
	if !errors.Is(err, ErrInvalidPriceBandReference) {
		t.Fatalf("Process() error = %v, want %v", err, ErrInvalidPriceBandReference)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Errorf("order status = %v, want NEW", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("order was added despite reference price belonging to another symbol")
	}
}

func TestPriceBandProductComparisonsDoNotOverflow(t *testing.T) {
	const max = ^uint64(0)
	if !productGreaterThanOrEqual(max, 10_000, max, 9_900) {
		t.Error("max*10000 should be >= max*9900")
	}
	if productGreaterThanOrEqual(max, 9_900, max, 10_000) {
		t.Error("max*9900 should not be >= max*10000")
	}
	if !productLessThanOrEqual(max, 10_000, max, 10_100) {
		t.Error("max*10000 should be <= max*10100")
	}
	if productLessThanOrEqual(max, 10_100, max, 10_000) {
		t.Error("max*10100 should not be <= max*10000")
	}
}

func TestEngineMarketOrderExemptFromPriceBand(t *testing.T) {
	symbol, book, reference := newPriceBandTestSetup(t, 100)
	_, _, account, _ := newMatchingTestSetup(t)
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeMarket, 0, 100)
	execution := newMatchingTestExecution()
	execution.ReferencePrice = &reference
	if _, err := newMatchingTestEngine(t, book).Process(order, execution); err != nil {
		t.Fatalf("Process() error = %v, want nil", err)
	}
}

func TestEnginePriceBandFullWidthAcceptsDoubleReference(t *testing.T) {
	symbol, book, reference := newPriceBandTestSetup(t, 10_000)
	_, _, account, _ := newMatchingTestSetup(t)
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 2*reference.Units(), 100)
	execution := newMatchingTestExecution()
	execution.ReferencePrice = &reference
	if _, err := newMatchingTestEngine(t, book).Process(order, execution); err != nil {
		t.Fatalf("Process() error = %v, want nil", err)
	}
	over := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 2*reference.Units()+1000, 100)
	if _, err := newMatchingTestEngine(t, book).Process(over, execution); !errors.Is(err, ErrPriceOutsideBand) {
		t.Fatalf("Process() error = %v, want %v", err, ErrPriceOutsideBand)
	}
}
