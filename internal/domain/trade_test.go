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
	makerOrderID := OrderID(1)
	takerOrderID := OrderID(2)
	makerAccountID := AccountID(1)
	takerAccountID := AccountID(2)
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

func newTestTrade(
	t *testing.T,
	symbol Symbol,
	makerOrderID OrderID,
	makerAccountID AccountID,
	takerOrderID OrderID,
	takerAccountID AccountID,
	price Price,
	quantity Quantity,
) Trade {
	t.Helper()
	executedAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	trade, err := NewTrade(
		TradeID(1),
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		OrderSideBuy,
		price,
		quantity,
		10,
		5,
		100,
		0,
		executedAt,
	)
	if err != nil {
		t.Fatalf("NewTrade() error = %v", err)
	}
	return trade
}

func TestTradeID(t *testing.T) {
	tests := []struct {
		name string
		id   TradeID
		want bool
	}{
		{"positive ID", TradeID(123), true},
		{"zero ID", TradeID(0), false},
		{"negative ID", TradeID(-1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.id.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
	if got := TradeID(123).String(); got != "123" {
		t.Errorf("String() = %q, want %q", got, "123")
	}
}

func TestNewTrade(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	executedAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	trade, err := NewTrade(
		TradeID(42),
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		OrderSideBuy,
		price,
		quantity,
		10,
		5,
		100,
		0,
		executedAt,
	)
	if err != nil {
		t.Fatalf("NewTrade() error = %v", err)
	}
	if trade.ID() != TradeID(42) {
		t.Errorf("ID() = %v, want 42", trade.ID())
	}
	if trade.Symbol() != symbol {
		t.Error("trade symbol mismatch")
	}
	if trade.MakerOrderID() != makerOrderID {
		t.Error("maker order ID mismatch")
	}
	if trade.MakerAccountID() != makerAccountID {
		t.Error("maker account ID mismatch")
	}
	if trade.TakerOrderID() != takerOrderID {
		t.Error("taker order ID mismatch")
	}
	if trade.TakerAccountID() != takerAccountID {
		t.Error("taker account ID mismatch")
	}
	if trade.TakerSide() != OrderSideBuy {
		t.Errorf("TakerSide() = %v, want BUY", trade.TakerSide())
	}
	if trade.Price() != price {
		t.Error("trade price mismatch")
	}
	if trade.Quantity() != quantity {
		t.Error("trade quantity mismatch")
	}
	if trade.TakerFee() != 10 {
		t.Errorf("TakerFee() = %d, want 10", trade.TakerFee())
	}
	if trade.MakerFee() != 5 {
		t.Errorf("MakerFee() = %d, want 5", trade.MakerFee())
	}
	if trade.Sequence() != 100 {
		t.Errorf("Sequence() = %d, want 100", trade.Sequence())
	}
	if trade.TradeIndex() != 0 {
		t.Errorf("TradeIndex() = %d, want 0", trade.TradeIndex())
	}
	if !trade.ExecutedAt().Equal(executedAt) {
		t.Errorf("ExecutedAt() = %v, want %v", trade.ExecutedAt(), executedAt)
	}
	if trade.ExecutedAt().Location() != time.UTC {
		t.Error("execution timestamp should use UTC")
	}
}

func TestNewTradeRejectsInvalidInputs(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	executedAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	otherBase, err := NewAsset("ETH", "Ethereum", 8)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := NewSymbol(
		"ETH-USDT",
		otherBase,
		symbol.QuoteAsset(),
		1000,
		100,
	)
	if err != nil {
		t.Fatal(err)
	}
	otherPrice, err := NewPrice(otherSymbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	otherQuantity, err := NewQuantity(otherSymbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		id           TradeID
		symbol       Symbol
		makerOrderID OrderID
		makerAccount AccountID
		takerOrderID OrderID
		takerAccount AccountID
		takerSide    OrderSide
		price        Price
		quantity     Quantity
		takerFee     int64
		makerFee     int64
		sequence     int64
		tradeIndex   int64
		executedAt   time.Time
		wantErr      error
	}{
		{
			name:         "zero trade ID",
			id:           TradeID(0),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeID,
		},
		{
			name:         "invalid symbol",
			id:           TradeID(1),
			symbol:       Symbol{},
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeSymbol,
		},
		{
			name:         "zero maker order ID",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: OrderID(0),
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeMakerOrder,
		},
		{
			name:         "zero taker order ID",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: OrderID(0),
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeTakerOrder,
		},
		{
			name:         "same order IDs",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: makerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrSameTradeOrders,
		},
		{
			name:         "zero maker account ID",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: AccountID(0),
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeMakerAccount,
		},
		{
			name:         "zero taker account ID",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: AccountID(0),
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeTakerAccount,
		},
		{
			name:         "same account IDs",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: makerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrSameTradeAccounts,
		},
		{
			name:         "invalid taker side",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSide(0),
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeSide,
		},
		{
			name:         "invalid price",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        Price{},
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradePrice,
		},
		{
			name:         "price symbol mismatch",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        otherPrice,
			quantity:     quantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrTradePriceSymbolMismatch,
		},
		{
			name:         "invalid quantity",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     Quantity{},
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeQuantity,
		},
		{
			name:         "quantity symbol mismatch",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     otherQuantity,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrTradeQuantitySymbolMismatch,
		},
		{
			name:         "zero sequence",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     0,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeSequence,
		},
		{
			name:         "negative sequence",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     -1,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeSequence,
		},
		{
			name:         "negative trade index",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			tradeIndex:   -1,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeIndex,
		},
		{
			name:         "negative taker fee",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			takerFee:     -1,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeFee,
		},
		{
			name:         "negative maker fee",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			makerFee:     -1,
			sequence:     100,
			executedAt:   executedAt,
			wantErr:      ErrInvalidTradeFee,
		},
		{
			name:         "zero execution timestamp",
			id:           TradeID(1),
			symbol:       symbol,
			makerOrderID: makerOrderID,
			makerAccount: makerAccountID,
			takerOrderID: takerOrderID,
			takerAccount: takerAccountID,
			takerSide:    OrderSideBuy,
			price:        price,
			quantity:     quantity,
			sequence:     100,
			executedAt:   time.Time{},
			wantErr:      ErrInvalidTradeTimestamp,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewTrade(
				tt.id,
				tt.symbol,
				tt.makerOrderID,
				tt.makerAccount,
				tt.takerOrderID,
				tt.takerAccount,
				tt.takerSide,
				tt.price,
				tt.quantity,
				tt.takerFee,
				tt.makerFee,
				tt.sequence,
				tt.tradeIndex,
				tt.executedAt,
			)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewTrade() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestTradeGetters(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	trade := newTestTrade(
		t,
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		price,
		quantity,
	)
	if trade.ID() != TradeID(1) {
		t.Error("ID() returned incorrect value")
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
	if trade.TakerSide() != OrderSideBuy {
		t.Error("TakerSide() returned incorrect value")
	}
	if trade.Price() != price {
		t.Error("Price() returned incorrect value")
	}
	if trade.Quantity() != quantity {
		t.Error("Quantity() returned incorrect value")
	}
	if trade.TakerFee() != 10 {
		t.Errorf("TakerFee() = %d, want 10", trade.TakerFee())
	}
	if trade.MakerFee() != 5 {
		t.Errorf("MakerFee() = %d, want 5", trade.MakerFee())
	}
	if trade.Sequence() != 100 {
		t.Errorf("Sequence() = %d, want 100", trade.Sequence())
	}
	if trade.TradeIndex() != 0 {
		t.Errorf("TradeIndex() = %d, want 0", trade.TradeIndex())
	}
	if trade.ExecutedAt().IsZero() {
		t.Error("ExecutedAt() returned zero timestamp")
	}
	if trade.ExecutedAt().Location() != time.UTC {
		t.Error("ExecutedAt() should return a UTC timestamp")
	}
}

func TestNewTradeNormalizesTimestampToUTC(t *testing.T) {
	symbol, makerOrderID, makerAccountID, takerOrderID, takerAccountID, price, quantity := newTradeTestData(t)
	location := time.FixedZone("UTC+05:30", 5*60*60+30*60)
	executedAt := time.Date(
		2026, time.December, 1,
		17, 30, 0, 0,
		location,
	)
	trade, err := NewTrade(
		TradeID(10),
		symbol,
		makerOrderID,
		makerAccountID,
		takerOrderID,
		takerAccountID,
		OrderSideSell,
		price,
		quantity,
		0,
		0,
		101,
		1,
		executedAt,
	)
	if err != nil {
		t.Fatalf("NewTrade() error = %v", err)
	}
	if trade.ExecutedAt().Location() != time.UTC {
		t.Error("execution timestamp was not normalized to UTC")
	}
	if !trade.ExecutedAt().Equal(executedAt) {
		t.Errorf("normalized timestamp = %v, want instant %v", trade.ExecutedAt(), executedAt)
	}
}

func TestNewTradeAllowsExecutionBelowMinimumOrderQuantity(t *testing.T) {
	base, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		base,
		quote,
		1000,
		100,
		SymbolConfig{
			MinQuantity:  1000,
			MaxQuantity:  10000,
			PriceBandBPS: 1000,
			Status:       SymbolStatusTrading,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	executionQuantity, err := NewQuantity(symbol, 200)
	if err != nil {
		t.Fatalf("NewQuantity() should allow a valid execution quantity: %v", err)
	}
	executedAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	trade, err := NewTrade(
		TradeID(1),
		symbol,
		OrderID(1),
		AccountID(1),
		OrderID(2),
		AccountID(2),
		OrderSideBuy,
		price,
		executionQuantity,
		0,
		0,
		100,
		0,
		executedAt,
	)
	if err != nil {
		t.Fatalf("NewTrade() rejected a valid execution quantity: %v", err)
	}
	if trade.Quantity().Units() != 200 {
		t.Errorf("Quantity() = %d, want 200", trade.Quantity().Units())
	}
}
