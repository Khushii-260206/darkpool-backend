package domain

import (
	"errors"
	"testing"
	"time"
)

func newTradeTestData(t *testing.T) (
	Symbol,
	OrderID,
	AccountID,
	OrderID,
	AccountID,
	Price,
	Quantity,
) {
	t.Helper()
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
	var makerOrderID OrderID
	makerOrderID[0] = 1
	var takerOrderID OrderID
	takerOrderID[0] = 2
	var makerAccountID AccountID
	makerAccountID[0] = 1
	var takerAccountID AccountID
	takerAccountID[0] = 2
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity
}

func TestNewTradeID(t *testing.T) {
	id, err := NewTradeID()
	if err != nil {
		t.Fatalf("NewTradeID() error = %v", err)
	}
	if id == (TradeID{}) {
		t.Fatal("NewTradeID() returned zero ID")
	}
	if version := id[6] >> 4; version != 4 {
		t.Errorf("UUID version = %d, want 4", version)
	}
	if variant := id[8] >> 6; variant != 2 {
		t.Errorf("UUID variant bits = %b, want 10", variant)
	}
}

func TestTradeIDString(t *testing.T) {
	id := TradeID{
		0x12, 0x34, 0x56, 0x78,
		0x9a, 0xbc,
		0xde, 0xf0,
		0x12, 0x34,
		0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0,
	}
	want := "12345678-9abc-def0-1234-56789abcdef0"
	if got := id.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestNewTradeIDUniqueness(t *testing.T) {
	first, err := NewTradeID()
	if err != nil {
		t.Fatalf("first NewTradeID() error = %v", err)
	}
	second, err := NewTradeID()
	if err != nil {
		t.Fatalf("second NewTradeID() error = %v", err)
	}
	if first == second {
		t.Fatal("generated duplicate TradeIDs")
	}
}

func TestNewTrade(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	trade, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if err != nil {
		t.Fatalf("NewTrade() error = %v", err)
	}
	if trade.id == (TradeID{}) {
		t.Error("trade ID should not be zero")
	}
	if trade.symbol != symbol {
		t.Error("trade symbol mismatch")
	}
	if trade.makerOrderID != makerOrderID {
		t.Error("maker order ID mismatch")
	}
	if trade.makerAccountID != makerAccountID {
		t.Error("maker account ID mismatch")
	}
	if trade.takerOrderID != takerOrderID {
		t.Error("taker order ID mismatch")
	}
	if trade.takerAccountID != takerAccountID {
		t.Error("taker account ID mismatch")
	}
	if trade.price != price {
		t.Error("trade price mismatch")
	}
	if trade.quantity != quantity {
		t.Error("trade quantity mismatch")
	}
	if trade.executedAt.IsZero() {
		t.Error("execution timestamp should not be zero")
	}
	if trade.executedAt.Location() != time.UTC {
		t.Error("execution timestamp should use UTC")
	}
}

func TestNewTradeRejectsZeroMakerOrderID(t *testing.T) {
	symbol, _, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		OrderID{},
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradeMakerOrder) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeMakerOrder)
	}
}

func TestNewTradeRejectsZeroTakerOrderID(t *testing.T) {
	symbol, makerOrderID, makerAccountID, _, takerAccountID, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		OrderID{},
		takerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradeTakerOrder) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeTakerOrder)
	}
}

func TestNewTradeRejectsSameOrderIDs(t *testing.T) {
	symbol, makerOrderID, makerAccountID, _, takerAccountID, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		makerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrSameTradeOrders) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrSameTradeOrders)
	}
}

func TestNewTradeRejectsZeroMakerAccountID(t *testing.T) {
	symbol, makerOrderID, _, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		AccountID{},
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradeMakerAccount) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeMakerAccount)
	}
}

func TestNewTradeRejectsZeroTakerAccountID(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, _, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		AccountID{},
		price,
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradeTakerAccount) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeTakerAccount)
	}
}

func TestNewTradeRejectsSameAccountIDs(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, _, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		makerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrSameTradeAccounts) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrSameTradeAccounts)
	}
}

func TestNewTradeRejectsInvalidPrice(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, _, quantity := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		Price{},
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradePrice) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradePrice)
	}
}

func TestNewTradeRejectsPriceSymbolMismatch(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, _, quantity := newTradeTestData(t)
	eth, err := NewAsset("ETH", "Ethereum", 8)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := NewSymbol("ETH-USDT", eth, symbol.QuoteAsset(), 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	otherPrice, err := NewPrice(otherSymbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		otherPrice,
		quantity,
	)
	if !errors.Is(err, ErrTradePriceSymbolMismatch) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrTradePriceSymbolMismatch)
	}
}

func TestNewTradeRejectsInvalidQuantity(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, _ := newTradeTestData(t)
	_, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		Quantity{},
	)
	if !errors.Is(err, ErrInvalidTradeQuantity) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeQuantity)
	}
}

func TestNewTradeRejectsQuantitySymbolMismatch(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, _ := newTradeTestData(t)
	eth, err := NewAsset("ETH", "Ethereum", 8)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := NewSymbol("ETH-USDT", eth, symbol.QuoteAsset(), 1000, 100)
	if err != nil {
		t.Fatal(err)
	}
	otherQuantity, err := NewQuantity(otherSymbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		otherQuantity,
	)
	if !errors.Is(err, ErrTradeQuantitySymbolMismatch) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrTradeQuantitySymbolMismatch)
	}
}

func TestTradeGetters(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	trade, err := NewTrade(
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if err != nil {
		t.Fatalf("NewTrade() error = %v", err)
	}
	if trade.ID() == (TradeID{}) {
		t.Error("ID() returned zero value")
	}
	if trade.Symbol() != symbol {
		t.Error("Symbol() returned incorrect value")
	}
	if trade.MakerOrderID() != makerOrderID {
		t.Error("MakerOrderID() returned incorrect value")
	}
	if trade.MakerAccountID() != makerAccountID {
		t.Error("MakerAccountID() returned incorrect value")
	}
	if trade.TakerOrderID() != takerOrderID {
		t.Error("TakerOrderID() returned incorrect value")
	}
	if trade.TakerAccountID() != takerAccountID {
		t.Error("TakerAccountID() returned incorrect value")
	}
	if trade.Price() != price {
		t.Error("Price() returned incorrect value")
	}
	if trade.Quantity() != quantity {
		t.Error("Quantity() returned incorrect value")
	}
	if trade.ExecutedAt().IsZero() {
		t.Error("ExecutedAt() returned zero timestamp")
	}
	if trade.ExecutedAt().Location() != time.UTC {
		t.Error("ExecutedAt() should return a UTC timestamp")
	}
}

func TestNewTradeGeneratesUniqueIDs(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	first, err := NewTrade(
		symbol, makerOrderID, makerAccountID,
		takerOrderID, takerAccountID, price, quantity,
	)
	if err != nil {
		t.Fatalf("first NewTrade() error = %v", err)
	}
	second, err := NewTrade(
		symbol, makerOrderID, makerAccountID,
		takerOrderID, takerAccountID, price, quantity,
	)
	if err != nil {
		t.Fatalf("second NewTrade() error = %v", err)
	}
	if first.ID() == second.ID() {
		t.Error("two trades should not have the same ID")
	}
}

func TestNewTradeRejectsInvalidSymbol(t *testing.T) {
	_, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	_, err := NewTrade(
		Symbol{},
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if !errors.Is(err, ErrInvalidTradeSymbol) {
		t.Errorf("NewTrade() error = %v, want %v", err, ErrInvalidTradeSymbol)
	}
}
