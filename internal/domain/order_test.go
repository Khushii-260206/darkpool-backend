package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestOrderStatusCanTransitionTo(t *testing.T) {
	tests := []struct {
		name string
		from OrderStatus
		to   OrderStatus
		want bool
	}{
		{"new to open", OrderStatusNew, OrderStatusOpen, true},
		{"new to rejected", OrderStatusNew, OrderStatusRejected, true},
		{"new to filled", OrderStatusNew, OrderStatusFilled, false},
		{"open to partially filled", OrderStatusOpen, OrderStatusPartiallyFilled, true},
		{"open to filled", OrderStatusOpen, OrderStatusFilled, true},
		{"open to cancelled", OrderStatusOpen, OrderStatusCancelled, true},
		{"open to expired", OrderStatusOpen, OrderStatusExpired, true},
		{"partially filled to filled", OrderStatusPartiallyFilled, OrderStatusFilled, true},
		{"partially filled to cancelled", OrderStatusPartiallyFilled, OrderStatusCancelled, true},
		{"partially filled to expired", OrderStatusPartiallyFilled, OrderStatusExpired, true},
		{"partially filled to open", OrderStatusPartiallyFilled, OrderStatusOpen, false},
		{"filled to cancelled", OrderStatusFilled, OrderStatusCancelled, false},
		{"cancelled to open", OrderStatusCancelled, OrderStatusOpen, false},
		{"rejected to open", OrderStatusRejected, OrderStatusOpen, false},
		{"expired to open", OrderStatusExpired, OrderStatusOpen, false},
		{"expired to cancelled", OrderStatusExpired, OrderStatusCancelled, false},
		{"invalid current status", OrderStatus(0), OrderStatusOpen, false},
		{"invalid next status", OrderStatusNew, OrderStatus(0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.from.CanTransitionTo(tt.to)
			if got != tt.want {
				t.Errorf("CanTransitionTo() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOrderID(t *testing.T) {
	tests := []struct {
		name string
		id   OrderID
		want bool
	}{
		{"positive ID", OrderID(123), true},
		{"zero ID", OrderID(0), false},
		{"negative ID", OrderID(-1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.id.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
	if got := OrderID(123).String(); got != "123" {
		t.Errorf("String() = %q, want %q", got, "123")
	}
}

func newOrderTestData(t *testing.T) (AccountID, Symbol, Quantity, Price) {
	t.Helper()
	accountID := AccountID(1)
	base, err := NewAsset("BTC", "Bitcoin", 5)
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
	quantity, err := NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	return accountID, symbol, quantity, price
}

func newTestOrder(
	t *testing.T,
	accountID AccountID,
	symbol Symbol,
	side OrderSide,
	orderType OrderType,
	price *Price,
	quantity Quantity,
) Order {
	t.Helper()
	createdAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	order, err := NewOrder(
		OrderID(1),
		"client-"+t.Name(),
		accountID,
		symbol,
		side,
		orderType,
		TimeInForceGTC,
		price,
		quantity,
		false,
		1,
		createdAt,
	)
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
	return order
}

func TestNewOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	tests := []struct {
		name      string
		orderType OrderType
		price     *Price
		tif       TimeInForce
	}{
		{
			name:      "valid limit order",
			orderType: OrderTypeLimit,
			price:     &price,
			tif:       TimeInForceGTC,
		},
		{
			name:      "valid market order",
			orderType: OrderTypeMarket,
			price:     nil,
			tif:       TimeInForceIOC,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order, err := NewOrder(
				OrderID(1),
				"client-"+tt.name,
				accountID,
				symbol,
				OrderSideBuy,
				tt.orderType,
				tt.tif,
				tt.price,
				quantity,
				false,
				1,
				time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC),
			)
			if err != nil {
				t.Fatalf("NewOrder() error = %v", err)
			}
			if !order.ID().IsValid() {
				t.Error("order ID is invalid")
			}
			if order.AccountID() != accountID {
				t.Error("account ID mismatch")
			}
			if order.Status() != OrderStatusNew {
				t.Errorf("status = %v, want NEW", order.Status())
			}
			if order.FilledUnits() != 0 {
				t.Errorf("FilledUnits() = %d, want 0", order.FilledUnits())
			}
			if order.CreatedAt().IsZero() {
				t.Error("createdAt is zero")
			}
			if order.Type() != tt.orderType {
				t.Errorf("OrderType() = %v, want %v", order.Type(), tt.orderType)
			}
			gotPrice, hasPrice := order.Price()
			if tt.price == nil && hasPrice {
				t.Error("market order unexpectedly has a price")
			}
			if tt.price != nil && (!hasPrice || gotPrice != *tt.price) {
				t.Error("limit order price mismatch")
			}
		})
	}
}

func TestNewOrderInvalidInputs(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	otherBase, err := NewAsset("ETH", "Ethereum", 5)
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
	otherQuantity, err := NewQuantity(otherSymbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	otherPrice, err := NewPrice(otherSymbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		id        OrderID
		clientID  string
		accountID AccountID
		symbol    Symbol
		side      OrderSide
		orderType OrderType
		tif       TimeInForce
		price     *Price
		quantity  Quantity
		postOnly  bool
		sequence  int64
		createdAt time.Time
		wantErr   error
	}{
		{
			name:      "zero order ID",
			id:        OrderID(0),
			clientID:  "client-1",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderID,
		},
		{
			name:      "zero account ID",
			id:        OrderID(1),
			clientID:  "client-2",
			accountID: AccountID(0),
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderAccount,
		},
		{
			name:      "invalid side",
			id:        OrderID(1),
			clientID:  "client-3",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSide(0),
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderSide,
		},
		{
			name:      "invalid order type",
			id:        OrderID(1),
			clientID:  "client-4",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderType(0),
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderType,
		},
		{
			name:      "limit order without price",
			id:        OrderID(1),
			clientID:  "client-5",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     nil,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrLimitOrderPriceRequired,
		},
		{
			name:      "market order with price",
			id:        OrderID(1),
			clientID:  "client-6",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeMarket,
			tif:       TimeInForceIOC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrMarketOrderPriceNotAllowed,
		},
		{
			name:      "quantity from another symbol",
			id:        OrderID(1),
			clientID:  "client-7",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  otherQuantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrOrderQuantitySymbolMismatch,
		},
		{
			name:      "invalid zero value quantity",
			id:        OrderID(1),
			clientID:  "client-8",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  Quantity{},
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderQuantity,
		},
		{
			name:      "invalid zero value symbol",
			id:        OrderID(1),
			clientID:  "client-9",
			accountID: accountID,
			symbol:    Symbol{},
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &price,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderSymbol,
		},
		{
			name:      "invalid zero value price",
			id:        OrderID(1),
			clientID:  "client-10",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &Price{},
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrInvalidOrderPrice,
		},
		{
			name:      "price from another symbol",
			id:        OrderID(1),
			clientID:  "client-11",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			price:     &otherPrice,
			quantity:  quantity,
			sequence:  1,
			createdAt: createdAt,
			wantErr:   ErrOrderPriceSymbolMismatch,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewOrder(
				tt.id,
				tt.clientID,
				tt.accountID,
				tt.symbol,
				tt.side,
				tt.orderType,
				tt.tif,
				tt.price,
				tt.quantity,
				tt.postOnly,
				tt.sequence,
				tt.createdAt,
			)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewOrder() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestOrderRemainingQuantity(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(
		t,
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	tests := []struct {
		name        string
		filledUnits int64
		want        int64
	}{
		{"nothing filled", 0, 1000},
		{"partially filled", 400, 600},
		{"completely filled", 1000, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOrder := order
			testOrder.filledUnits = tt.filledUnits
			if got := testOrder.RemainingQuantity(); got != tt.want {
				t.Errorf("RemainingQuantity() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestOrderApplyFill(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(
		t,
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err := order.Open(); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	tests := []struct {
		name          string
		fillUnits     int64
		wantFilled    int64
		wantRemaining int64
		wantStatus    OrderStatus
	}{
		{"partial fill", 300, 300, 700, OrderStatusPartiallyFilled},
		{"complete fill", 1000, 1000, 0, OrderStatusFilled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOrder := order
			fill, err := NewQuantity(symbol, tt.fillUnits)
			if err != nil {
				t.Fatal(err)
			}
			if err := testOrder.ApplyFill(fill); err != nil {
				t.Fatalf("ApplyFill() error = %v", err)
			}
			if testOrder.FilledUnits() != tt.wantFilled {
				t.Errorf("FilledUnits() = %d, want %d",
					testOrder.FilledUnits(), tt.wantFilled)
			}
			if got := testOrder.RemainingQuantity(); got != tt.wantRemaining {
				t.Errorf("RemainingQuantity() = %d, want %d", got, tt.wantRemaining)
			}
			if testOrder.Status() != tt.wantStatus {
				t.Errorf("Status() = %v, want %v", testOrder.Status(), tt.wantStatus)
			}
		})
	}
}

func TestOrderApplyFillRejectsInvalidFills(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(
		t,
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	otherBase, err := NewAsset("ETH", "Ethereum", 5)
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
	otherFill, err := NewQuantity(otherSymbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	overfill, err := NewQuantity(symbol, 1100)
	if err != nil {
		t.Fatal(err)
	}
	validFill, err := NewQuantity(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		order   Order
		fill    Quantity
		wantErr error
	}{
		{"zero value fill", order, Quantity{}, ErrInvalidOrderFill},
		{"fill from another symbol", order, otherFill, ErrOrderFillSymbolMismatch},
		{"fill exceeds remaining quantity", order, overfill, ErrOrderOverfill},
		{
			"order is still new",
			func() Order { o := order; o.status = OrderStatusNew; return o }(),
			validFill,
			ErrOrderNotFillable,
		},
		{
			"order is cancelled",
			func() Order { o := order; o.status = OrderStatusCancelled; return o }(),
			validFill,
			ErrOrderNotFillable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.order
			err := tt.order.ApplyFill(tt.fill)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ApplyFill() error = %v, want %v", err, tt.wantErr)
			}
			if tt.order.FilledUnits() != before.FilledUnits() {
				t.Error("filled units changed after rejected fill")
			}
			if tt.order.Status() != before.Status() {
				t.Error("status changed after rejected fill")
			}
		})
	}
}

func TestOrderCancelOpenOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
	if err := order.Open(); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := order.Cancel(); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if order.Status() != OrderStatusCancelled {
		t.Errorf("Status() = %v, want CANCELLED", order.Status())
	}
	if order.FilledUnits() != 0 {
		t.Errorf("FilledUnits() = %d, want 0", order.FilledUnits())
	}
	if got := order.RemainingQuantity(); got != 1000 {
		t.Errorf("RemainingQuantity() = %d, want 1000", got)
	}
}

func TestOrderCancelPartiallyFilledOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	fill, err := NewQuantity(symbol, 400)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.ApplyFill(fill); err != nil {
		t.Fatalf("ApplyFill() error = %v", err)
	}
	if err := order.Cancel(); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if order.Status() != OrderStatusCancelled {
		t.Errorf("Status() = %v, want CANCELLED", order.Status())
	}
	if order.FilledUnits() != 400 {
		t.Errorf("FilledUnits() = %d, want 400", order.FilledUnits())
	}
	if got := order.RemainingQuantity(); got != 600 {
		t.Errorf("RemainingQuantity() = %d, want 600", got)
	}
}

func TestOrderCancelRejectsInvalidStates(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
	tests := []struct {
		name   string
		status OrderStatus
	}{
		{"new order", OrderStatusNew},
		{"filled order", OrderStatusFilled},
		{"already cancelled order", OrderStatusCancelled},
		{"rejected order", OrderStatusRejected},
		{"expired order", OrderStatusExpired},
		{"invalid status", OrderStatus(0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOrder := order
			testOrder.status = tt.status
			beforeFilled := testOrder.FilledUnits()
			beforeStatus := testOrder.Status()
			err := testOrder.Cancel()
			if !errors.Is(err, ErrOrderNotCancellable) {
				t.Errorf("Cancel() error = %v, want %v", err, ErrOrderNotCancellable)
			}
			if testOrder.Status() != beforeStatus {
				t.Error("status changed after rejected cancellation")
			}
			if testOrder.FilledUnits() != beforeFilled {
				t.Error("filled units changed after rejected cancellation")
			}
		})
	}
}

func TestOrderOpenAndReject(t *testing.T) {
	t.Run("opens a new order", func(t *testing.T) {
		accountID, symbol, quantity, price := newOrderTestData(t)
		order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
		if err := order.Open(); err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		if order.Status() != OrderStatusOpen {
			t.Errorf("Status() = %v, want OPEN", order.Status())
		}
		if err := order.Open(); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Errorf("second Open() error = %v, want %v", err, ErrInvalidOrderTransition)
		}
	})

	t.Run("rejects a new order", func(t *testing.T) {
		accountID, symbol, quantity, price := newOrderTestData(t)
		order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
		if err := order.Reject(); err != nil {
			t.Fatalf("Reject() error = %v", err)
		}
		if order.Status() != OrderStatusRejected {
			t.Errorf("Status() = %v, want REJECTED", order.Status())
		}
		if err := order.Open(); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Errorf("Open() after rejection error = %v, want %v", err, ErrInvalidOrderTransition)
		}
	})
}

func TestOrderExpire(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	if err := order.Expire(); err != nil {
		t.Fatalf("Expire() error = %v", err)
	}
	if order.Status() != OrderStatusExpired {
		t.Errorf("Status() = %v, want EXPIRED", order.Status())
	}
	if err := order.Cancel(); !errors.Is(err, ErrOrderNotCancellable) {
		t.Errorf("Cancel() after expiry error = %v, want %v", err, ErrOrderNotCancellable)
	}
}

func TestOrderGetters(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order := newTestOrder(t, accountID, symbol, OrderSideBuy, OrderTypeLimit, &price, quantity)
	if order.AccountID() != accountID {
		t.Error("AccountID() returned incorrect value")
	}
	if order.Symbol() != symbol {
		t.Error("Symbol() returned incorrect value")
	}
	if order.Side() != OrderSideBuy {
		t.Error("Side() returned incorrect value")
	}
	if order.Type() != OrderTypeLimit {
		t.Error("OrderType() returned incorrect value")
	}
	gotPrice, ok := order.Price()
	if !ok || gotPrice != price {
		t.Error("Price() returned incorrect value")
	}
	if order.Quantity() != quantity {
		t.Error("Quantity() returned incorrect value")
	}
	if order.FilledUnits() != 0 {
		t.Error("FilledUnits() should initially be zero")
	}
	if order.Status() != OrderStatusNew {
		t.Error("Status() should initially be NEW")
	}
	if order.CreatedAt().IsZero() {
		t.Error("CreatedAt() should not be zero")
	}
	if !order.ID().IsValid() {
		t.Error("ID() should return a valid OrderID")
	}
	if order.ClientOrderID() == "" {
		t.Error("ClientOrderID() should not be empty")
	}
	if order.TimeInForce() != TimeInForceGTC {
		t.Error("TimeInForce() should be GTC")
	}
	if order.PostOnly() {
		t.Error("PostOnly() should initially be false")
	}
	if order.SequenceCreated() != 1 {
		t.Errorf("SequenceCreated() = %d, want 1", order.SequenceCreated())
	}
}

func TestNewOrderAdditionalValidation(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	createdAt := time.Date(
		2026, time.December, 1,
		12, 0, 0, 0,
		time.UTC,
	)
	tests := []struct {
		name      string
		clientID  string
		orderType OrderType
		tif       TimeInForce
		postOnly  bool
		wantErr   error
	}{
		{
			name:      "empty client order ID",
			clientID:  "   ",
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			wantErr:   ErrInvalidClientOrderID,
		},
		{
			name:      "client order ID exceeds maximum length",
			clientID:  strings.Repeat("a", MaxClientOrderIDLength+1),
			orderType: OrderTypeLimit,
			tif:       TimeInForceGTC,
			wantErr:   ErrClientOrderIDTooLong,
		},
		{
			name:      "market order with GTC",
			clientID:  "client-market-gtc",
			orderType: OrderTypeMarket,
			tif:       TimeInForceGTC,
			wantErr:   ErrMarketOrderRequiresIOC,
		},
		{
			name:      "market order with FOK",
			clientID:  "client-market-fok",
			orderType: OrderTypeMarket,
			tif:       TimeInForceFOK,
		},
		{
			name:      "post-only market order",
			clientID:  "client-post-only",
			orderType: OrderTypeMarket,
			tif:       TimeInForceIOC,
			postOnly:  true,
			wantErr:   ErrPostOnlyRequiresLimit,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var orderPrice *Price
			if tt.orderType == OrderTypeLimit {
				orderPrice = &price
			}
			_, err := NewOrder(
				OrderID(1),
				tt.clientID,
				accountID,
				symbol,
				OrderSideBuy,
				tt.orderType,
				tt.tif,
				orderPrice,
				quantity,
				tt.postOnly,
				1,
				createdAt,
			)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestNewOrderPreservesSymbolConfiguration(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 5)
	if err != nil {
		t.Fatal(err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		1_000,
		100,
		SymbolConfig{
			MinQuantity:  100,
			MaxQuantity:  10_000,
			PriceBandBPS: 500,
			Status:       SymbolStatusTrading,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := NewQuantity(symbol, 1_000)
	if err != nil {
		t.Fatal(err)
	}
	price, err := NewPrice(symbol, 60_000_000_000)
	if err != nil {
		t.Fatal(err)
	}
	order, err := NewOrder(
		1,
		"configuration-test",
		1,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		TimeInForceGTC,
		&price,
		quantity,
		false,
		1,
		time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
	if order.Symbol() != symbol {
		t.Error("order did not preserve the original symbol configuration")
	}
	if order.Quantity().Symbol() != symbol {
		t.Error("order quantity did not preserve the original symbol")
	}
	gotPrice, ok := order.Price()
	if !ok {
		t.Fatal("expected limit order to have a price")
	}
	if gotPrice.Symbol() != symbol {
		t.Error("order price did not preserve the original symbol")
	}
}

func TestOrderMutationMethodsHandleNilReceiver(t *testing.T) {
	var order *Order
	if err := order.Open(); !errors.Is(err, ErrInvalidOrderTransition) {
		t.Errorf("Open() error = %v, want %v", err, ErrInvalidOrderTransition)
	}
	if err := order.Reject(); !errors.Is(err, ErrInvalidOrderTransition) {
		t.Errorf("Reject() error = %v, want %v", err, ErrInvalidOrderTransition)
	}
	if err := order.Expire(); !errors.Is(err, ErrInvalidOrderTransition) {
		t.Errorf("Expire() error = %v, want %v", err, ErrInvalidOrderTransition)
	}
	if err := order.Cancel(); !errors.Is(err, ErrOrderNotCancellable) {
		t.Errorf("Cancel() error = %v, want %v", err, ErrOrderNotCancellable)
	}
	if err := order.ApplyFill(Quantity{}); !errors.Is(err, ErrOrderNotFillable) {
		t.Errorf("ApplyFill() error = %v, want %v", err, ErrOrderNotFillable)
	}
}

func TestNewOrderRejectsNonTradingSymbol(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)

	statuses := []struct {
		name   string
		status SymbolStatus
	}{
		{"halted", SymbolStatusHalted},
		{"disabled", SymbolStatusDisabled},
	}

	for _, tc := range statuses {
		t.Run(tc.name, func(t *testing.T) {
			nonTradingSymbol, err := NewSymbolWithConfig(symbol.Code(), symbol.BaseAsset(), symbol.QuoteAsset(), symbol.TickSize(), symbol.LotSize(), SymbolConfig{MinQuantity: symbol.MinQuantity(), MaxQuantity: symbol.MaxQuantity(), PriceBandBPS: symbol.PriceBandBPS(), Status: tc.status})
			if err != nil {
				t.Fatal(err)
			}

			nonTradingQuantity, err := NewQuantity(nonTradingSymbol, quantity.Units())
			if err != nil {
				t.Fatal(err)
			}

			nonTradingPrice, err := NewPrice(nonTradingSymbol, price.Units())
			if err != nil {
				t.Fatal(err)
			}

			_, err = NewOrder(OrderID(999), "status-test", accountID, nonTradingSymbol, OrderSideBuy, OrderTypeLimit, TimeInForceGTC, &nonTradingPrice, nonTradingQuantity, false, 1, time.Now())
			if !errors.Is(err, ErrSymbolNotTrading) {
				t.Fatalf("expected ErrSymbolNotTrading, got %v", err)
			}
		})
	}
}

func TestNewOrderPostOnlyTimeInForce(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	tests := []struct {
		name      string
		orderType OrderType
		tif       TimeInForce
		postOnly  bool
		wantErr   error
	}{
		{"limit GTC post-only", OrderTypeLimit, TimeInForceGTC, true, nil},
		{"limit IOC post-only", OrderTypeLimit, TimeInForceIOC, true, ErrPostOnlyRequiresGTC},
		{"limit FOK post-only", OrderTypeLimit, TimeInForceFOK, true, ErrPostOnlyRequiresGTC},
		{"limit GTC regular", OrderTypeLimit, TimeInForceGTC, false, nil},
		{"limit IOC regular", OrderTypeLimit, TimeInForceIOC, false, nil},
		{"limit FOK regular", OrderTypeLimit, TimeInForceFOK, false, nil},
		{"market GTC post-only", OrderTypeMarket, TimeInForceGTC, true, ErrPostOnlyRequiresLimit},
		{"market IOC post-only", OrderTypeMarket, TimeInForceIOC, true, ErrPostOnlyRequiresLimit},
		{"market FOK post-only", OrderTypeMarket, TimeInForceFOK, true, ErrPostOnlyRequiresLimit},
		{"market GTC regular", OrderTypeMarket, TimeInForceGTC, false, ErrMarketOrderRequiresIOC},
		{"market IOC regular", OrderTypeMarket, TimeInForceIOC, false, nil},
		{"market FOK regular", OrderTypeMarket, TimeInForceFOK, false, nil},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var orderPrice *Price
			if tt.orderType == OrderTypeLimit {
				orderPrice = &price
			}
			_, err := NewOrder(OrderID(i+1), "client-"+tt.name, accountID, symbol, OrderSideBuy, tt.orderType, tt.tif, orderPrice, quantity, tt.postOnly, int64(i+1), time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewOrder() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
