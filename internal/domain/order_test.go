package domain

import (
	"errors"
	"testing"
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
		{"partially filled to filled", OrderStatusPartiallyFilled, OrderStatusFilled, true},
		{"partially filled to cancelled", OrderStatusPartiallyFilled, OrderStatusCancelled, true},
		{"partially filled to open", OrderStatusPartiallyFilled, OrderStatusOpen, false},
		{"filled to cancelled", OrderStatusFilled, OrderStatusCancelled, false},
		{"cancelled to open", OrderStatusCancelled, OrderStatusOpen, false},
		{"rejected to open", OrderStatusRejected, OrderStatusOpen, false},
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

func TestNewOrderID(t *testing.T) {
	id, err := NewOrderID()
	if err != nil {
		t.Fatalf("NewOrderID() error = %v", err)
	}
	if id == (OrderID{}) {
		t.Fatal("NewOrderID() returned zero ID")
	}
	if version := id[6] >> 4; version != 4 {
		t.Errorf("UUID version = %d, want 4", version)
	}
	if variant := id[8] >> 6; variant != 2 {
		t.Errorf("UUID variant bits = %b, want 10", variant)
	}
}

func TestOrderIDString(t *testing.T) {
	id := OrderID{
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

func TestNewOrderIDUniqueness(t *testing.T) {
	first, err := NewOrderID()
	if err != nil {
		t.Fatalf("first NewOrderID() error = %v", err)
	}
	second, err := NewOrderID()
	if err != nil {
		t.Fatalf("second NewOrderID() error = %v", err)
	}
	if first == second {
		t.Fatal("generated duplicate OrderIDs")
	}
}

func newOrderTestData(t *testing.T) (AccountID, Symbol, Quantity, Price) {
	t.Helper()
	var accountID AccountID
	accountID[0] = 1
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

func TestNewOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	tests := []struct {
		name      string
		orderType OrderType
		price     *Price
	}{
		{
			name:      "valid limit order",
			orderType: OrderTypeLimit,
			price:     &price,
		},
		{
			name:      "valid market order",
			orderType: OrderTypeMarket,
			price:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order, err := NewOrder(
				accountID,
				symbol,
				OrderSideBuy,
				tt.orderType,
				tt.price,
				quantity,
			)
			if err != nil {
				t.Fatalf("NewOrder() error = %v", err)
			}
			if order.id == (OrderID{}) {
				t.Error("order ID is zero")
			}
			if order.accountID != accountID {
				t.Error("account ID mismatch")
			}
			if order.status != OrderStatusNew {
				t.Errorf("status = %v, want NEW", order.status)
			}
			if order.filledUnits != 0 {
				t.Errorf("filledUnits = %d, want 0", order.filledUnits)
			}
			if order.createdAt.IsZero() {
				t.Error("createdAt is zero")
			}
			if order.orderType == OrderTypeLimit && order.price == nil {
				t.Error("limit order has no price")
			}
			if order.orderType == OrderTypeMarket && order.price != nil {
				t.Error("market order unexpectedly has a price")
			}
		})
	}
}

func TestNewOrderInvalidInputs(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	otherBase, err := NewAsset("ETH", "Ethereum", 8)
	if err != nil {
		t.Fatal(err)
	}
	otherSymbol, err := NewSymbol("ETH-USDT", otherBase, symbol.QuoteAsset(), 1000, 100)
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
	tests := []struct {
		name      string
		accountID AccountID
		symbol    Symbol
		side      OrderSide
		orderType OrderType
		price     *Price
		quantity  Quantity
		wantErr   error
	}{
		{
			name:      "zero account ID",
			accountID: AccountID{},
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &price,
			quantity:  quantity,
			wantErr:   ErrInvalidOrderAccount,
		},
		{
			name:      "invalid side",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSide(0),
			orderType: OrderTypeLimit,
			price:     &price,
			quantity:  quantity,
			wantErr:   ErrInvalidOrderSide,
		},
		{
			name:      "invalid order type",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderType(0),
			price:     &price,
			quantity:  quantity,
			wantErr:   ErrInvalidOrderType,
		},
		{
			name:      "limit order without price",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     nil,
			quantity:  quantity,
			wantErr:   ErrLimitOrderPriceRequired,
		},
		{
			name:      "market order with price",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeMarket,
			price:     &price,
			quantity:  quantity,
			wantErr:   ErrMarketOrderPriceNotAllowed,
		},
		{
			name:      "quantity from another symbol",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &price,
			quantity:  otherQuantity,
			wantErr:   ErrOrderQuantitySymbolMismatch,
		},
		{
			name:      "invalid zero value quantity",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &price,
			quantity:  Quantity{},
			wantErr:   ErrInvalidOrderQuantity,
		},
		{
			name:      "invalid zero value symbol",
			accountID: accountID,
			symbol:    Symbol{},
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &price,
			quantity:  quantity,
			wantErr:   ErrInvalidOrderSymbol,
		},
		{
			name:      "invalid zero value price",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &Price{},
			quantity:  quantity,
			wantErr:   ErrInvalidOrderPrice,
		},
		{
			name:      "price from another symbol",
			accountID: accountID,
			symbol:    symbol,
			side:      OrderSideBuy,
			orderType: OrderTypeLimit,
			price:     &otherPrice,
			quantity:  quantity,
			wantErr:   ErrOrderPriceSymbolMismatch,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewOrder(
				tt.accountID,
				tt.symbol,
				tt.side,
				tt.orderType,
				tt.price,
				tt.quantity,
			)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewOrder() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestOrderRemainingQuantity(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
	tests := []struct {
		name        string
		filledUnits int64
		want        int64
	}{
		{
			name:        "nothing filled",
			filledUnits: 0,
			want:        1000,
		},
		{
			name:        "partially filled",
			filledUnits: 400,
			want:        600,
		},
		{
			name:        "completely filled",
			filledUnits: 1000,
			want:        0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOrder := order
			testOrder.filledUnits = tt.filledUnits
			got := testOrder.RemainingQuantity()
			if got != tt.want {
				t.Errorf("RemainingQuantity() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestOrderApplyFill(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatal(err)
	}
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
		{
			name:          "partial fill",
			fillUnits:     300,
			wantFilled:    300,
			wantRemaining: 700,
			wantStatus:    OrderStatusPartiallyFilled,
		},
		{
			name:          "complete fill",
			fillUnits:     1000,
			wantFilled:    1000,
			wantRemaining: 0,
			wantStatus:    OrderStatusFilled,
		},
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
			if testOrder.filledUnits != tt.wantFilled {
				t.Errorf("filledUnits = %d, want %d",
					testOrder.filledUnits, tt.wantFilled)
			}
			if got := testOrder.RemainingQuantity(); got != tt.wantRemaining {
				t.Errorf("RemainingQuantity() = %d, want %d",
					got, tt.wantRemaining)
			}
			if testOrder.status != tt.wantStatus {
				t.Errorf("status = %v, want %v",
					testOrder.status, tt.wantStatus)
			}
		})
	}
}

func TestOrderApplyFillRejectsInvalidFills(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatal(err)
	}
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
	otherFill, err := NewQuantity(otherSymbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	overfill, err := NewQuantity(symbol, 1100)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	tests := []struct {
		name    string
		order   Order
		fill    Quantity
		wantErr error
	}{
		{
			name:    "zero value fill",
			order:   order,
			fill:    Quantity{},
			wantErr: ErrInvalidOrderFill,
		},
		{
			name:    "fill from another symbol",
			order:   order,
			fill:    otherFill,
			wantErr: ErrOrderFillSymbolMismatch,
		},
		{
			name:    "fill exceeds remaining quantity",
			order:   order,
			fill:    overfill,
			wantErr: ErrOrderOverfill,
		},
		{
			name:    "order is still new",
			order:   func() Order { o := order; o.status = OrderStatusNew; return o }(),
			fill:    otherFill,
			wantErr: ErrOrderNotFillable,
		},
		{
			name:    "order is cancelled",
			order:   func() Order { o := order; o.status = OrderStatusCancelled; return o }(),
			fill:    otherFill,
			wantErr: ErrOrderNotFillable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.order
			err := tt.order.ApplyFill(tt.fill)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ApplyFill() error = %v, want %v",
					err, tt.wantErr)
			}
			if tt.order.filledUnits != before.filledUnits {
				t.Error("filledUnits changed after rejected fill")
			}
			if tt.order.status != before.status {
				t.Error("status changed after rejected fill")
			}
		})
	}
}

func TestOrderCancelOpenOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := order.Cancel(); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if order.status != OrderStatusCancelled {
		t.Errorf("status = %v, want CANCELLED", order.status)
	}
	if order.filledUnits != 0 {
		t.Errorf("filledUnits = %d, want 0", order.filledUnits)
	}
	if got := order.RemainingQuantity(); got != 1000 {
		t.Errorf("RemainingQuantity() = %d, want 1000", got)
	}
}

func TestOrderCancelPartiallyFilledOrder(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatal(err)
	}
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
	if order.status != OrderStatusCancelled {
		t.Errorf("status = %v, want CANCELLED", order.status)
	}
	if order.filledUnits != 400 {
		t.Errorf("filledUnits = %d, want 400", order.filledUnits)
	}
	if got := order.RemainingQuantity(); got != 600 {
		t.Errorf("RemainingQuantity() = %d, want 600", got)
	}
}

func TestOrderCancelRejectsInvalidStates(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		status OrderStatus
	}{
		{"new order", OrderStatusNew},
		{"filled order", OrderStatusFilled},
		{"already cancelled order", OrderStatusCancelled},
		{"rejected order", OrderStatusRejected},
		{"invalid status", OrderStatus(0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOrder := order
			testOrder.status = tt.status
			beforeFilled := testOrder.filledUnits
			beforeStatus := testOrder.status
			err := testOrder.Cancel()
			if !errors.Is(err, ErrOrderNotCancellable) {
				t.Errorf("Cancel() error = %v, want %v",
					err, ErrOrderNotCancellable)
			}
			if testOrder.status != beforeStatus {
				t.Error("status changed after rejected cancellation")
			}
			if testOrder.filledUnits != beforeFilled {
				t.Error("filledUnits changed after rejected cancellation")
			}
		})
	}
}

func TestOrderOpenAndReject(t *testing.T) {
	t.Run("opens a new order", func(t *testing.T) {
		accountID, symbol, quantity, price := newOrderTestData(t)
		order, err := NewOrder(
			accountID,
			symbol,
			OrderSideBuy,
			OrderTypeLimit,
			&price,
			quantity,
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := order.Open(); err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		if order.Status() != OrderStatusOpen {
			t.Errorf("Status() = %v, want OPEN", order.Status())
		}
		if err := order.Open(); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Errorf("second Open() error = %v, want %v",
				err, ErrInvalidOrderTransition)
		}
	})

	t.Run("rejects a new order", func(t *testing.T) {
		accountID, symbol, quantity, price := newOrderTestData(t)
		order, err := NewOrder(
			accountID,
			symbol,
			OrderSideBuy,
			OrderTypeLimit,
			&price,
			quantity,
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := order.Reject(); err != nil {
			t.Fatalf("Reject() error = %v", err)
		}
		if order.Status() != OrderStatusRejected {
			t.Errorf("Status() = %v, want REJECTED", order.Status())
		}
		if err := order.Open(); !errors.Is(err, ErrInvalidOrderTransition) {
			t.Errorf("Open() after rejection error = %v, want %v",
				err, ErrInvalidOrderTransition)
		}
	})
}

func TestOrderGetters(t *testing.T) {
	accountID, symbol, quantity, price := newOrderTestData(t)
	order, err := NewOrder(
		accountID,
		symbol,
		OrderSideBuy,
		OrderTypeLimit,
		&price,
		quantity,
	)
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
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
		t.Error("Type() returned incorrect value")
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
	if order.ID() == (OrderID{}) {
		t.Error("ID() should not return a zero OrderID")
	}
}
