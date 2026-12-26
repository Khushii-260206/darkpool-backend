package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const MaxClientOrderIDLength = 128

type OrderID int64

func (id OrderID) IsValid() bool {
	return id > 0
}

func (id OrderID) String() string {
	return fmt.Sprintf("%d", id)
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

type TimeInForce uint8

const (
	TimeInForceGTC TimeInForce = iota + 1
	TimeInForceIOC
	TimeInForceFOK
)

func (t TimeInForce) IsValid() bool {
	return t == TimeInForceGTC ||
		t == TimeInForceIOC ||
		t == TimeInForceFOK
}

type OrderStatus uint8

const (
	OrderStatusNew OrderStatus = iota + 1
	OrderStatusOpen
	OrderStatusPartiallyFilled
	OrderStatusFilled
	OrderStatusCancelled
	OrderStatusRejected
	OrderStatusExpired
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusNew,
		OrderStatusOpen,
		OrderStatusPartiallyFilled,
		OrderStatusFilled,
		OrderStatusCancelled,
		OrderStatusRejected,
		OrderStatusExpired:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsTerminal() bool {
	return s == OrderStatusFilled ||
		s == OrderStatusCancelled ||
		s == OrderStatusRejected ||
		s == OrderStatusExpired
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
			next == OrderStatusCancelled ||
			next == OrderStatusExpired
	case OrderStatusPartiallyFilled:
		return next == OrderStatusPartiallyFilled ||
			next == OrderStatusFilled ||
			next == OrderStatusCancelled ||
			next == OrderStatusExpired
	default:
		return false
	}
}

type Order struct {
	id            OrderID
	clientOrderID string
	accountID     AccountID
	symbol        Symbol
	side          OrderSide
	orderType     OrderType
	timeInForce   TimeInForce
	price         *Price
	maxPrice      *Price
	quantity      Quantity
	filledUnits   int64
	status        OrderStatus
	postOnly      bool
	seqCreated    int64
	createdAt     time.Time
}

func (o Order) ID() OrderID {
	return o.id
}

func (o Order) ClientOrderID() string {
	return o.clientOrderID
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

func (o Order) TimeInForce() TimeInForce {
	return o.timeInForce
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

func (o Order) PostOnly() bool {
	return o.postOnly
}

func (o Order) SequenceCreated() int64 {
	return o.seqCreated
}

func (o Order) CreatedAt() time.Time {
	return o.createdAt
}

func (o Order) RemainingQuantity() int64 {
	return o.quantity.Units() - o.filledUnits
}

func (o *Order) transitionTo(next OrderStatus) error {
	if o == nil || !o.status.CanTransitionTo(next) {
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

func (o *Order) Expire() error {
	return o.transitionTo(OrderStatusExpired)
}

func (o Order) ValidateFill(fill Quantity) error {
	if o.status != OrderStatusOpen &&
		o.status != OrderStatusPartiallyFilled {
		return ErrOrderNotFillable
	}
	if !o.symbol.IsValid() ||
		!o.quantity.IsValid() ||
		o.quantity.Symbol() != o.symbol {
		return ErrInvalidOrderFill
	}
	if o.filledUnits < 0 || o.filledUnits >= o.quantity.Units() {
		return ErrInvalidOrderFill
	}
	if !fill.symbol.IsValid() {
		return ErrInvalidOrderFill
	}
	if fill.symbol != o.symbol {
		return ErrOrderFillSymbolMismatch
	}
	fillUnits := fill.Units()
	if fillUnits <= 0 ||
		uint64(fillUnits) > o.symbol.MaxQuantity() ||
		uint64(fillUnits)%o.symbol.LotSize() != 0 {
		return ErrInvalidOrderFill
	}
	if fillUnits > o.RemainingQuantity() {
		return ErrOrderOverfill
	}
	newFilledUnits := o.filledUnits + fillUnits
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
	if o == nil {
		return ErrOrderNotFillable
	}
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

func (o *Order) Decrement(by Quantity) error {
	if o == nil ||
		(o.status != OrderStatusOpen && o.status != OrderStatusPartiallyFilled) {
		return ErrOrderNotDecrementable
	}
	units := by.Units()
	if by.Symbol() != o.symbol ||
		!by.IsValid() ||
		units >= o.RemainingQuantity() {
		return ErrInvalidOrderDecrement
	}
	o.quantity.units -= units
	return nil
}

func (o *Order) Cancel() error {
	if o == nil {
		return ErrOrderNotCancellable
	}
	if err := o.transitionTo(OrderStatusCancelled); err != nil {
		return ErrOrderNotCancellable
	}
	return nil
}

var (
	ErrInvalidOrderID              = errors.New("order ID must be positive")
	ErrInvalidOrderAccount         = errors.New("order account ID is invalid")
	ErrInvalidClientOrderID        = errors.New("client order ID is empty or has invalid characters")
	ErrClientOrderIDTooLong        = errors.New("client order ID exceeds maximum length")
	ErrInvalidOrderSequence        = errors.New("order creation sequence must be positive")
	ErrInvalidOrderTimestamp       = errors.New("order creation timestamp is required")
	ErrInvalidOrderSymbol          = errors.New("order symbol is invalid")
	ErrInvalidOrderSide            = errors.New("order side is invalid")
	ErrInvalidOrderType            = errors.New("order type is invalid")
	ErrInvalidTimeInForce          = errors.New("order time in force is invalid")
	ErrInvalidOrderQuantity        = errors.New("order quantity is invalid")
	ErrOrderQuantitySymbolMismatch = errors.New("order quantity symbol does not match order symbol")
	ErrLimitOrderPriceRequired     = errors.New("limit order requires a price")
	ErrMarketOrderPriceNotAllowed  = errors.New("market order cannot have a limit price")
	ErrInvalidOrderPrice           = errors.New("order price is invalid")
	ErrOrderPriceSymbolMismatch    = errors.New("order price symbol does not match order symbol")
	ErrPostOnlyRequiresLimit       = errors.New("post-only is only valid for limit orders")
	ErrMarketOrderRequiresIOC      = errors.New("market orders must use IOC or FOK")
	ErrOrderNotFillable            = errors.New("order is not in a fillable state")
	ErrInvalidOrderFill            = errors.New("order fill quantity is invalid")
	ErrOrderFillSymbolMismatch     = errors.New("order fill symbol does not match order symbol")
	ErrOrderOverfill               = errors.New("order fill exceeds remaining quantity")
	ErrOrderNotCancellable         = errors.New("order is not in a cancellable state")
	ErrOrderNotDecrementable       = errors.New("order is not in a decrementable state")
	ErrInvalidOrderDecrement       = errors.New("order decrement must be a valid quantity smaller than the remainder")
	ErrInvalidOrderTransition      = errors.New("invalid order status transition")
	ErrPostOnlyRequiresGTC         = errors.New("post-only orders must use GTC")
	ErrOrderNotAmendable           = errors.New("order is not in an amendable state")
	ErrAmendQuantityNotAboveFilled = errors.New("amended quantity must be greater than the filled quantity")
)

func NewOrder(
	id OrderID,
	clientOrderID string,
	accountID AccountID,
	symbol Symbol,
	side OrderSide,
	orderType OrderType,
	timeInForce TimeInForce,
	price *Price,
	quantity Quantity,
	postOnly bool,
	seqCreated int64,
	createdAt time.Time,
) (Order, error) {
	if !id.IsValid() {
		return Order{}, ErrInvalidOrderID
	}
	if !accountID.IsValid() {
		return Order{}, ErrInvalidOrderAccount
	}
	clientOrderID = strings.TrimSpace(clientOrderID)
	if clientOrderID == "" {
		return Order{}, ErrInvalidClientOrderID
	}
	if !isStorableText(clientOrderID) {
		return Order{}, ErrInvalidClientOrderID
	}
	if len([]rune(clientOrderID)) > MaxClientOrderIDLength {
		return Order{}, ErrClientOrderIDTooLong
	}
	if seqCreated <= 0 {
		return Order{}, ErrInvalidOrderSequence
	}
	if createdAt.IsZero() {
		return Order{}, ErrInvalidOrderTimestamp
	}
	if !symbol.IsValid() {
		return Order{}, ErrInvalidOrderSymbol
	}
	if !symbol.IsTrading() {
		return Order{}, ErrSymbolNotTrading
	}
	if !side.IsValid() {
		return Order{}, ErrInvalidOrderSide
	}
	if !orderType.IsValid() {
		return Order{}, ErrInvalidOrderType
	}
	if !timeInForce.IsValid() {
		return Order{}, ErrInvalidTimeInForce
	}
	if postOnly && orderType != OrderTypeLimit {
		return Order{}, ErrPostOnlyRequiresLimit
	}
	if postOnly && timeInForce != TimeInForceGTC {
		return Order{}, ErrPostOnlyRequiresGTC
	}
	if orderType == OrderTypeMarket &&
		timeInForce != TimeInForceIOC &&
		timeInForce != TimeInForceFOK {
		return Order{}, ErrMarketOrderRequiresIOC
	}
	if !quantity.IsValid() {
		return Order{}, ErrInvalidOrderQuantity
	}
	if quantity.Symbol() != symbol {
		return Order{}, ErrOrderQuantitySymbolMismatch
	}
	if err := symbol.ValidateQuantity(uint64(quantity.Units())); err != nil {
		return Order{}, fmt.Errorf("%w: %w", ErrInvalidOrderQuantity, err)
	}
	switch orderType {
	case OrderTypeLimit:
		if price == nil {
			return Order{}, ErrLimitOrderPriceRequired
		}
		validPrice, err := NewPrice(price.Symbol(), price.Units())
		if err != nil {
			return Order{}, ErrInvalidOrderPrice
		}
		if validPrice.Symbol() != symbol {
			return Order{}, ErrOrderPriceSymbolMismatch
		}
		if _, err := QuoteNotional(validPrice, quantity); err != nil {
			return Order{}, err
		}
		price = &validPrice
	case OrderTypeMarket:
		if price != nil {
			return Order{}, ErrMarketOrderPriceNotAllowed
		}
	}
	return Order{
		id:            id,
		clientOrderID: clientOrderID,
		accountID:     accountID,
		symbol:        symbol,
		side:          side,
		orderType:     orderType,
		timeInForce:   timeInForce,
		price:         price,
		quantity:      quantity,
		filledUnits:   0,
		status:        OrderStatusNew,
		postOnly:      postOnly,
		seqCreated:    seqCreated,
		createdAt:     createdAt.UTC(),
	}, nil
}
