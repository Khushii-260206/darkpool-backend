package matching

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func newMatchingTestSetup(t *testing.T) (
	domain.Symbol,
	*orderbook.OrderBook,
	domain.AccountID,
	domain.AccountID,
) {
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
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	account1, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	account2, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	return symbol, book, account1.ID(), account2.ID()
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
	quantity, err := domain.NewQuantity(symbol, quantityUnits)
	if err != nil {
		t.Fatal(err)
	}
	var price *domain.Price
	if orderType == domain.OrderTypeLimit {
		p, err := domain.NewPrice(symbol, priceUnits)
		if err != nil {
			t.Fatal(err)
		}
		price = &p
	}
	order, err := domain.NewOrder(accountID, symbol, side, orderType, price, quantity)
	if err != nil {
		t.Fatal(err)
	}
	return &order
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

func TestEngineMatchesAtMakerPrice(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 61_000_000_000, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if got := trades[0].Price().Units(); got != 60_000_000_000 {
		t.Errorf("trade price = %d, want maker price 60000000000", got)
	}
	if trades[0].Quantity().Units() != 1000 {
		t.Errorf("trade quantity = %d, want 1000", trades[0].Quantity().Units())
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if maker.Status() != domain.OrderStatusFilled {
		t.Errorf("maker status = %v, want FILLED", maker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); exists {
		t.Error("filled maker still exists in order book")
	}
	if _, exists := book.BestAsk(); exists {
		t.Error("ask side should be empty")
	}
}

func TestEnginePartiallyFillsMaker(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 400)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if maker.Status() != domain.OrderStatusPartiallyFilled {
		t.Errorf("maker status = %v, want PARTIALLY_FILLED", maker.Status())
	}
	if maker.RemainingQuantity() != 600 {
		t.Errorf("maker remaining = %d, want 600", maker.RemainingQuantity())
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
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 1000)
	trades, err := engine.Process(order)
	if err != nil {
		t.Fatal(err)
	}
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
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeMarket, 0, 1000)
	trades, err := engine.Process(order)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if order.Status() != domain.OrderStatusCancelled {
		t.Errorf("order status = %v, want CANCELLED", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); exists {
		t.Error("market order should never rest in the book")
	}
}

func TestEnginePreventsSelfTrade(t *testing.T) {
	symbol, book, account, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 0 {
		t.Errorf("trade count = %d, want 0", len(trades))
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("taker status = %v, want CANCELLED", taker.Status())
	}
	if maker.Status() != domain.OrderStatusOpen {
		t.Errorf("maker status = %v, want OPEN", maker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); !exists {
		t.Error("maker order should remain in the book")
	}
}

func TestEngineDoesNotCancelNonCrossingSameAccountOrder(t *testing.T) {
	symbol, book, account, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 59_000_000_000, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 0 {
		t.Fatalf("trade count = %d, want 0", len(trades))
	}
	if taker.Status() != domain.OrderStatusOpen {
		t.Errorf("taker status = %v, want OPEN", taker.Status())
	}
	if maker.Status() != domain.OrderStatusOpen {
		t.Errorf("maker status = %v, want OPEN", maker.Status())
	}
	if _, exists := book.GetOrderSnapshot(taker.ID()); !exists {
		t.Error("non-crossing incoming order should rest in the book")
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); !exists {
		t.Error("existing maker should remain in the book")
	}
}

func TestEngineMatchesMultiplePriceLevels(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	higherAsk := newMatchingTestOrder(t, symbol, makerAccount2.ID(), domain.OrderSideSell, domain.OrderTypeLimit, 61_000_000_000, 1000)
	addRestingOrder(t, book, higherAsk)
	lowerAsk := newMatchingTestOrder(t, symbol, makerAccount1, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, lowerAsk)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 61_000_000_000, 1500)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != lowerAsk.ID() {
		t.Error("first trade should execute against the lower-priced ask")
	}
	if trades[1].MakerOrderID() != higherAsk.ID() {
		t.Error("second trade should execute against the higher-priced ask")
	}
	if trades[0].Price().Units() != 60_000_000_000 {
		t.Errorf("first trade price = %d, want 60000000000", trades[0].Price().Units())
	}
	if trades[1].Price().Units() != 61_000_000_000 {
		t.Errorf("second trade price = %d, want 61000000000", trades[1].Price().Units())
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
	if bestAsk, exists := book.BestAsk(); !exists {
		t.Fatal("expected remaining ask liquidity")
	} else if bestAsk.Units() != 61_000_000_000 {
		t.Errorf("best ask = %d, want 61000000000", bestAsk.Units())
	}
	snapshot, exists := book.GetOrderSnapshot(higherAsk.ID())
	if !exists {
		t.Fatal("partially filled higher ask should remain in book")
	}
	if snapshot.RemainingQuantity != 500 {
		t.Errorf("higher ask remaining = %d, want 500", snapshot.RemainingQuantity)
	}
	if higherAsk.Status() != domain.OrderStatusPartiallyFilled {
		t.Errorf("higher ask status = %v, want PARTIALLY_FILLED", higherAsk.Status())
	}
}

func TestEnginePreservesFIFOAtSamePrice(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	firstMaker := newMatchingTestOrder(t, symbol, makerAccount1, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 500)
	addRestingOrder(t, book, firstMaker)
	secondMaker := newMatchingTestOrder(t, symbol, makerAccount2.ID(), domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 500)
	addRestingOrder(t, book, secondMaker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 700)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != firstMaker.ID() {
		t.Error("first trade should execute against the oldest maker")
	}
	if trades[1].MakerOrderID() != secondMaker.ID() {
		t.Error("second trade should execute against the newer maker")
	}
	if firstMaker.Status() != domain.OrderStatusFilled {
		t.Errorf("first maker status = %v, want FILLED", firstMaker.Status())
	}
	if secondMaker.Status() != domain.OrderStatusPartiallyFilled {
		t.Errorf("second maker status = %v, want PARTIALLY_FILLED", secondMaker.Status())
	}
	if secondMaker.RemainingQuantity() != 300 {
		t.Errorf("second maker remaining = %d, want 300", secondMaker.RemainingQuantity())
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
}

func TestEngineMarketOrderConsumesMultiplePriceLevels(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	makerAccount3, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	asks := []struct {
		accountID domain.AccountID
		price     int64
	}{
		{makerAccount3.ID(), 62_000_000_000},
		{makerAccount2.ID(), 61_000_000_000},
		{makerAccount1, 60_000_000_000},
	}
	for _, ask := range asks {
		maker := newMatchingTestOrder(t, symbol, ask.accountID, domain.OrderSideSell, domain.OrderTypeLimit, ask.price, 500)
		addRestingOrder(t, book, maker)
	}
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeMarket, 0, 1500)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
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
		if trade.Quantity().Units() != 500 {
			t.Errorf("trade %d quantity = %d, want 500", i, trade.Quantity().Units())
		}
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("market order status = %v, want FILLED", taker.Status())
	}
	if _, exists := book.BestAsk(); exists {
		t.Error("all ask liquidity should have been consumed")
	}
	if _, exists := book.GetOrderSnapshot(taker.ID()); exists {
		t.Error("market order should never rest in the book")
	}
}

func TestEngineMatchesAgainstPreviouslyPartiallyFilledMaker(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	firstTaker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 400)
	if _, err := engine.Process(firstTaker); err != nil {
		t.Fatal(err)
	}
	secondAccount, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	secondTaker := newMatchingTestOrder(t, symbol, secondAccount.ID(), domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 600)
	trades, err := engine.Process(secondTaker)
	if err != nil {
		t.Fatalf("second Process() error = %v", err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if trades[0].MakerOrderID() != maker.ID() {
		t.Error("trade should execute against the partially filled maker")
	}
	if maker.Status() != domain.OrderStatusFilled {
		t.Errorf("maker status = %v, want FILLED", maker.Status())
	}
	if secondTaker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", secondTaker.Status())
	}
	if _, exists := book.GetOrderSnapshot(maker.ID()); exists {
		t.Error("filled maker should be removed from the book")
	}
}

func TestEngineCancelsPartiallyFilledMarketOrderRemainder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 400)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeMarket, 0, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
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
		t.Error("market order remainder must not rest in the book")
	}
}

func TestEngineRestsRemainingPartiallyFilledLimitOrder(t *testing.T) {
	symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 400)
	addRestingOrder(t, book, maker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if taker.Status() != domain.OrderStatusPartiallyFilled {
		t.Errorf("taker status = %v, want PARTIALLY_FILLED", taker.Status())
	}
	if taker.RemainingQuantity() != 600 {
		t.Errorf("remaining quantity = %d, want 600", taker.RemainingQuantity())
	}
	snapshot, exists := book.GetOrderSnapshot(taker.ID())
	if !exists {
		t.Fatal("remaining limit order should rest in the book")
	}
	if snapshot.RemainingQuantity != 600 {
		t.Errorf("book remaining quantity = %d, want 600", snapshot.RemainingQuantity)
	}
}

func TestEngineSellMatchesHighestBidFirst(t *testing.T) {
	symbol, book, makerAccount1, takerAccount := newMatchingTestSetup(t)
	makerAccount2, err := domain.NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	lowerBid := newMatchingTestOrder(t, symbol, makerAccount1, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, lowerBid)
	higherBid := newMatchingTestOrder(t, symbol, makerAccount2.ID(), domain.OrderSideBuy, domain.OrderTypeLimit, 61_000_000_000, 1000)
	addRestingOrder(t, book, higherBid)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1500)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 2 {
		t.Fatalf("trade count = %d, want 2", len(trades))
	}
	if trades[0].MakerOrderID() != higherBid.ID() {
		t.Error("first trade should execute against the highest bid")
	}
	if trades[1].MakerOrderID() != lowerBid.ID() {
		t.Error("second trade should execute against the lower bid")
	}
	if trades[0].Price().Units() != 61_000_000_000 {
		t.Errorf("first trade price = %d, want 61000000000", trades[0].Price().Units())
	}
	if trades[1].Price().Units() != 60_000_000_000 {
		t.Errorf("second trade price = %d, want 60000000000", trades[1].Price().Units())
	}
	if lowerBid.RemainingQuantity() != 500 {
		t.Errorf("lower bid remaining = %d, want 500", lowerBid.RemainingQuantity())
	}
	if taker.Status() != domain.OrderStatusFilled {
		t.Errorf("taker status = %v, want FILLED", taker.Status())
	}
}

func TestEnginePreventsSelfTradeAfterEarlierExecution(t *testing.T) {
	symbol, book, externalMakerAccount, takerAccount := newMatchingTestSetup(t)
	selfMaker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 61_000_000_000, 500)
	addRestingOrder(t, book, selfMaker)
	externalMaker := newMatchingTestOrder(t, symbol, externalMakerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 500)
	addRestingOrder(t, book, externalMaker)
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 61_000_000_000, 1000)
	trades, err := engine.Process(taker)
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 1 {
		t.Fatalf("trade count = %d, want 1", len(trades))
	}
	if trades[0].MakerOrderID() != externalMaker.ID() {
		t.Error("the external maker should execute first")
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("taker status = %v, want CANCELLED", taker.Status())
	}
	if taker.RemainingQuantity() != 500 {
		t.Errorf("taker remaining = %d, want 500", taker.RemainingQuantity())
	}
	if selfMaker.Status() != domain.OrderStatusOpen {
		t.Errorf("self maker status = %v, want OPEN", selfMaker.Status())
	}
	if _, exists := book.GetOrderSnapshot(selfMaker.ID()); !exists {
		t.Error("self maker should remain in the book")
	}
}

func TestEngineRejectsDuplicateIncomingOrderIDBeforeMutation(t *testing.T) {
	symbol, book, makerAccount, _ := newMatchingTestSetup(t)
	maker := newMatchingTestOrder(t, symbol, makerAccount, domain.OrderSideSell, domain.OrderTypeLimit, 60_000_000_000, 1000)
	addRestingOrder(t, book, maker)
	duplicate := *maker
	duplicateOrder := &duplicate
	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Process(duplicateOrder)
	if !errors.Is(err, orderbook.ErrDuplicateOrder) {
		t.Fatalf("Process() error = %v, want ErrDuplicateOrder", err)
	}
	if duplicateOrder.Status() != domain.OrderStatusOpen {
		t.Errorf("duplicate order status = %v, want OPEN (unchanged)", duplicateOrder.Status())
	}
	if maker.Status() != domain.OrderStatusOpen {
		t.Errorf("existing maker status = %v, want OPEN", maker.Status())
	}
	if maker.RemainingQuantity() != 1000 {
		t.Errorf("maker remaining = %d, want 1000", maker.RemainingQuantity())
	}
}
