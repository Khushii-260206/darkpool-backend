package domain

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type OrderID [16]byte

func NewOrderID() (OrderID, error) {
	var id OrderID
	if _, err := rand.Read(id[:]); err != nil {
		return OrderID{}, fmt.Errorf("generate order ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id, nil
}

func (id OrderID) String() string {
	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		id[0:4],
		id[4:6],
		id[6:8],
		id[8:10],
		id[10:16],
	)
}

type OrderSide uint8

const (
	OrderSideBuy OrderSide = iota + 1
	OrderSideSell
)

func (s OrderSide) IsValid() bool {
	return s == OrderSideBuy || s == OrderSideSell
}

type OrderType uint8

const (
	OrderTypeLimit OrderType = iota + 1
	OrderTypeMarket
)

func (t OrderType) IsValid() bool {
	return t == OrderTypeLimit || t == OrderTypeMarket
}

type OrderStatus uint8

const (
	OrderStatusNew OrderStatus = iota + 1
	OrderStatusOpen
	OrderStatusPartiallyFilled
	OrderStatusFilled
	OrderStatusCancelled
	OrderStatusRejected
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusNew,
		OrderStatusOpen,
		OrderStatusPartiallyFilled,
		OrderStatusFilled,
		OrderStatusCancelled,
		OrderStatusRejected:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsTerminal() bool {
	return s == OrderStatusFilled ||
		s == OrderStatusCancelled ||
		s == OrderStatusRejected
}

func (s OrderStatus) CanTransitionTo(next OrderStatus) bool {
	if !s.IsValid() || !next.IsValid() {
		return false
	}
	switch s {
	case OrderStatusNew:
		return next == OrderStatusOpen ||
			next == OrderStatusRejected

	case OrderStatusOpen:
		return next == OrderStatusPartiallyFilled ||
			next == OrderStatusFilled ||
			next == OrderStatusCancelled

	case OrderStatusPartiallyFilled:
		return next == OrderStatusPartiallyFilled ||
			next == OrderStatusFilled ||
			next == OrderStatusCancelled
	default:
		return false
	}
}

type Order struct {
	id          OrderID
	accountID   AccountID
	symbol      Symbol
	side        OrderSide
	orderType   OrderType
	price       *Price
	quantity    Quantity
	filledUnits int64
	status      OrderStatus
	createdAt   time.Time
}

func (o Order) ID() OrderID {
	return o.id
}

func (o Order) AccountID() AccountID {
	return o.accountID
}

func (o Order) Symbol() Symbol {
	return o.symbol
}

func (o Order) Side() OrderSide {
	return o.side
}

func (o Order) Type() OrderType {
	return o.orderType
}

func (o Order) Price() (Price, bool) {
	if o.price == nil {
		return Price{}, false
	}
	return *o.price, true
}

func (o Order) Quantity() Quantity {
	return o.quantity
}

func (o Order) FilledUnits() int64 {
	return o.filledUnits
}

func (o Order) Status() OrderStatus {
	return o.status
}

func (o Order) CreatedAt() time.Time {
	return o.createdAt
}

func (o Order) RemainingQuantity() int64 {
	return o.quantity.Units() - o.filledUnits
}

func (o *Order) transitionTo(next OrderStatus) error {
	if !o.status.CanTransitionTo(next) {
		return ErrInvalidOrderTransition
	}
	o.status = next
	return nil
}

func (o *Order) Open() error {
	return o.transitionTo(OrderStatusOpen)
}

func (o *Order) Reject() error {
	return o.transitionTo(OrderStatusRejected)
}

func (o Order) ValidateFill(fill Quantity) error {
	if o.status != OrderStatusOpen &&
		o.status != OrderStatusPartiallyFilled {
		return ErrOrderNotFillable
	}
	if o.filledUnits < 0 || o.filledUnits >= o.quantity.Units() {
		return ErrInvalidOrderFill
	}
	validFill, err := NewQuantity(fill.Symbol(), fill.Units())
	if err != nil {
		return ErrInvalidOrderFill
	}
	if validFill.Symbol() != o.symbol {
		return ErrOrderFillSymbolMismatch
	}
	if validFill.Units() > o.RemainingQuantity() {
		return ErrOrderOverfill
	}
	newFilledUnits := o.filledUnits + validFill.Units()
	nextStatus := OrderStatusPartiallyFilled
	if newFilledUnits == o.quantity.Units() {
		nextStatus = OrderStatusFilled
	}
	if !o.status.CanTransitionTo(nextStatus) {
		return ErrOrderNotFillable
	}
	return nil
}

func (o *Order) ApplyFill(fill Quantity) error {
	if err := o.ValidateFill(fill); err != nil {
		return err
	}
	newFilledUnits := o.filledUnits + fill.Units()
	nextStatus := OrderStatusPartiallyFilled
	if newFilledUnits == o.quantity.Units() {
		nextStatus = OrderStatusFilled
	}
	if err := o.transitionTo(nextStatus); err != nil {
		return err
	}
	o.filledUnits = newFilledUnits
	return nil
}

func (o *Order) Cancel() error {
	if err := o.transitionTo(OrderStatusCancelled); err != nil {
		return ErrOrderNotCancellable
	}
	return nil
}

var (
	ErrInvalidOrderAccount         = errors.New("order account ID is invalid")
	ErrInvalidOrderSymbol          = errors.New("order symbol is invalid")
	ErrInvalidOrderSide            = errors.New("order side is invalid")
	ErrInvalidOrderType            = errors.New("order type is invalid")
	ErrInvalidOrderQuantity        = errors.New("order quantity is invalid")
	ErrOrderQuantitySymbolMismatch = errors.New("order quantity symbol does not match order symbol")
	ErrLimitOrderPriceRequired     = errors.New("limit order requires a price")
	ErrMarketOrderPriceNotAllowed  = errors.New("market order cannot have a limit price")
	ErrInvalidOrderPrice           = errors.New("order price is invalid")
	ErrOrderPriceSymbolMismatch    = errors.New("order price symbol does not match order symbol")
	ErrOrderNotFillable            = errors.New("order is not in a fillable state")
	ErrInvalidOrderFill            = errors.New("order fill quantity is invalid")
	ErrOrderFillSymbolMismatch     = errors.New("order fill symbol does not match order symbol")
	ErrOrderOverfill               = errors.New("order fill exceeds remaining quantity")
	ErrOrderNotCancellable         = errors.New("order is not in a cancellable state")
	ErrInvalidOrderTransition      = errors.New("invalid order status transition")
)

func NewOrder(
	accountID AccountID,
	symbol Symbol,
	side OrderSide,
	orderType OrderType,
	price *Price,
	quantity Quantity,
) (Order, error) {
	if accountID == (AccountID{}) {
		return Order{}, ErrInvalidOrderAccount
	}
	validSymbol, err := NewSymbol(
		symbol.Code(),
		symbol.BaseAsset(),
		symbol.QuoteAsset(),
		symbol.TickSize(),
		symbol.LotSize(),
	)
	if err != nil {
		return Order{}, ErrInvalidOrderSymbol
	}
	symbol = validSymbol
	if !side.IsValid() {
		return Order{}, ErrInvalidOrderSide
	}
	if !orderType.IsValid() {
		return Order{}, ErrInvalidOrderType
	}
	validQuantity, err := NewQuantity(quantity.Symbol(), quantity.Units())
	if err != nil {
		return Order{}, ErrInvalidOrderQuantity
	}
	if validQuantity.Symbol() != symbol {
		return Order{}, ErrOrderQuantitySymbolMismatch
	}
	quantity = validQuantity
	switch orderType {
	case OrderTypeLimit:
		if price == nil {
			return Order{}, ErrLimitOrderPriceRequired
		}
		validPrice, err := NewPrice(
			price.Symbol(),
			price.Units(),
		)
		if err != nil {
			return Order{}, ErrInvalidOrderPrice
		}
		if validPrice.Symbol() != symbol {
			return Order{}, ErrOrderPriceSymbolMismatch
		}
		price = &validPrice
	case OrderTypeMarket:
		if price != nil {
			return Order{}, ErrMarketOrderPriceNotAllowed
		}
	}
	id, err := NewOrderID()
	if err != nil {
		return Order{}, fmt.Errorf("create order ID: %w", err)
	}
	return Order{
		id:          id,
		accountID:   accountID,
		symbol:      symbol,
		side:        side,
		orderType:   orderType,
		price:       price,
		quantity:    quantity,
		filledUnits: 0,
		status:      OrderStatusNew,
		createdAt:   time.Now().UTC(),
	}, nil
}
