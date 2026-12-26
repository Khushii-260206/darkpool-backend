package orderbook

import (
	"container/list"
	"errors"
	"fmt"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidOrderSide           = errors.New("order side is invalid")
	ErrInvalidOrderType           = errors.New("order type is invalid")
	ErrOrderNotFound              = errors.New("order not found in order book")
	ErrOrderNotFilled             = errors.New("order is not fully filled")
	ErrInvalidIncomingOrderStatus = errors.New("incoming order must be NEW")
	ErrDuplicateFill              = errors.New("order is filled more than once in one match")
	ErrDuplicateCancel            = errors.New("order is changed more than once in one match")
)

type OrderBook struct {
	symbol    domain.Symbol
	bids      levelTree
	asks      levelTree
	bidLevels map[int64]*PriceLevel
	askLevels map[int64]*PriceLevel
	orders    map[domain.OrderID]*domain.Order
	free      []*domain.Order
	spare     []*PriceLevel
}

const maxPooled = 1024

func (o *OrderBook) newOrder(value domain.Order) *domain.Order {
	if last := len(o.free) - 1; last >= 0 {
		order := o.free[last]
		o.free = o.free[:last]
		*order = value
		return order
	}
	order := value
	return &order
}

func (o *OrderBook) release(order *domain.Order) {
	if len(o.free) < maxPooled {
		*order = domain.Order{}
		o.free = append(o.free, order)
	}
}

type OrderSnapshot struct {
	ID                domain.OrderID
	AccountID         domain.AccountID
	Symbol            domain.Symbol
	Side              domain.OrderSide
	Type              domain.OrderType
	Price             domain.Price
	HasPrice          bool
	Quantity          domain.Quantity
	FilledUnits       int64
	RemainingQuantity int64
	Status            domain.OrderStatus
	CreatedAt         time.Time
}

func NewOrderBook(symbol domain.Symbol) (*OrderBook, error) {
	if !symbol.IsValid() {
		return nil, fmt.Errorf("invalid order book symbol")
	}
	return &OrderBook{
		symbol:    symbol,
		bidLevels: make(map[int64]*PriceLevel),
		askLevels: make(map[int64]*PriceLevel),
		orders:    make(map[domain.OrderID]*domain.Order),
	}, nil
}

func (o *OrderBook) Symbol() domain.Symbol {
	return o.symbol
}

func (o *OrderBook) GetOrderSnapshot(id domain.OrderID) (OrderSnapshot, bool) {
	order, exists := o.orders[id]
	if !exists {
		return OrderSnapshot{}, false
	}
	return snapshotOf(order), true
}

func SnapshotOf(order domain.Order) OrderSnapshot {
	return snapshotOf(&order)
}

func snapshotOf(order *domain.Order) OrderSnapshot {
	price, hasPrice := order.Price()
	return OrderSnapshot{
		ID:                order.ID(),
		AccountID:         order.AccountID(),
		Symbol:            order.Symbol(),
		Side:              order.Side(),
		Type:              order.Type(),
		Price:             price,
		HasPrice:          hasPrice,
		Quantity:          order.Quantity(),
		FilledUnits:       order.FilledUnits(),
		RemainingQuantity: order.RemainingQuantity(),
		Status:            order.Status(),
		CreatedAt:         order.CreatedAt(),
	}
}

type Fill struct {
	OrderID  domain.OrderID
	Quantity domain.Quantity
}

func (o *OrderBook) OpposingOrderSnapshots(
	side domain.OrderSide,
) ([]OrderSnapshot, error) {
	snapshots := make([]OrderSnapshot, 0)
	err := o.WalkOpposingOrders(side, func(snapshot OrderSnapshot) (bool, error) {
		snapshots = append(snapshots, snapshot)
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return snapshots, nil
}

func (o *OrderBook) WalkOpposingOrders(
	side domain.OrderSide,
	visit func(OrderSnapshot) (bool, error),
) error {
	if o == nil {
		return errors.New("order book is nil")
	}
	var opposing *levelTree
	switch side {
	case domain.OrderSideBuy:
		opposing = &o.asks
	case domain.OrderSideSell:
		opposing = &o.bids
	default:
		return ErrInvalidOrderSide
	}
	var walkErr error
	opposing.walk(func(_ int64, level *PriceLevel) bool {
		if level == nil {
			walkErr = errors.New("nil price level in order book")
			return false
		}
		for element := level.orders.Front(); element != nil; element = element.Next() {
			order, ok := element.Value.(*domain.Order)
			if !ok || order == nil {
				walkErr = ErrCorruptPriceLevelOrder
				return false
			}
			more, err := visit(snapshotOf(order))
			if err != nil || !more {
				walkErr = err
				return false
			}
		}
		return true
	})
	return walkErr
}

func (o *OrderBook) validateOrder(
	order *domain.Order,
	expectedStatus domain.OrderStatus,
) error {
	if order == nil {
		return ErrNilOrder
	}
	if _, exists := o.orders[order.ID()]; exists {
		return ErrDuplicateOrder
	}
	if order.Symbol() != o.symbol {
		return ErrOrderSymbolMismatch
	}
	if !order.Side().IsValid() {
		return ErrInvalidOrderSide
	}
	if !order.Type().IsValid() {
		return ErrInvalidOrderType
	}
	if order.Status() != expectedStatus {
		if expectedStatus == domain.OrderStatusNew {
			return ErrInvalidIncomingOrderStatus
		}
		return ErrInvalidRestingStatus
	}
	quantity, err := domain.NewQuantity(
		order.Quantity().Symbol(),
		order.Quantity().Units(),
	)
	if err != nil {
		return err
	}
	if quantity.Symbol() != o.symbol {
		return ErrOrderSymbolMismatch
	}
	switch order.Type() {
	case domain.OrderTypeLimit:
		price, exists := order.Price()
		if !exists {
			return ErrInvalidOrderType
		}
		validPrice, err := domain.NewPrice(
			price.Symbol(),
			price.Units(),
		)
		if err != nil {
			return err
		}
		if validPrice.Symbol() != o.symbol {
			return ErrOrderSymbolMismatch
		}
	case domain.OrderTypeMarket:
		if _, exists := order.Price(); exists {
			return ErrInvalidOrderType
		}
	default:
		return ErrInvalidOrderType
	}
	return nil
}

func (o *OrderBook) ValidateIncomingOrder(order *domain.Order) error {
	return o.validateOrder(order, domain.OrderStatusNew)
}

func (o *OrderBook) ValidateOrderFill(
	id domain.OrderID,
	quantity domain.Quantity,
) error {
	if o == nil {
		return errors.New("order book is nil")
	}
	order, exists := o.orders[id]
	if !exists {
		return ErrOrderNotFound
	}
	return order.ValidateFill(quantity)
}

func (o *OrderBook) ApplyOrderFill(
	id domain.OrderID,
	quantity domain.Quantity,
) error {
	return o.ApplyMatch([]Fill{{OrderID: id, Quantity: quantity}}, nil)
}

type MatchChanges struct {
	Fills      []Fill
	Cancels    []domain.OrderID
	Decrements []Fill
	Resting    *domain.Order
	Replaces   domain.OrderID
}

func (o *OrderBook) ApplyMatch(fills []Fill, resting *domain.Order) error {
	return o.ApplyChanges(MatchChanges{Fills: fills, Resting: resting})
}

func (o *OrderBook) ApplyChanges(changes MatchChanges) error {
	if o == nil {
		return errors.New("order book is nil")
	}
	staged, err := o.stageFills(changes.Fills)
	if err != nil {
		return err
	}
	seen := make(map[domain.OrderID]struct{}, len(staged))
	for _, fill := range changes.Fills {
		seen[fill.OrderID] = struct{}{}
	}
	cancelled, err := o.stageCancels(changes.Cancels, seen)
	if err != nil {
		return err
	}
	decremented, err := o.stageDecrements(changes.Decrements, seen)
	if err != nil {
		return err
	}
	if err := o.placeResting(changes, seen); err != nil {
		return err
	}
	staged = append(staged, cancelled...)
	for _, next := range append(staged, decremented...) {
		o.commitOrder(next)
	}
	return nil
}

func (o *OrderBook) placeResting(
	changes MatchChanges,
	seen map[domain.OrderID]struct{},
) error {
	var detached *detachedOrder
	if changes.Replaces != 0 {
		if _, changed := seen[changes.Replaces]; changed {
			return ErrDuplicateCancel
		}
		var err error
		detached, err = o.detach(changes.Replaces)
		if err != nil {
			return err
		}
	}
	if changes.Resting != nil {
		if err := o.AddOrder(changes.Resting); err != nil {
			if detached != nil {
				o.reattach(detached)
			}
			return fmt.Errorf("add resting order: %w", err)
		}
	}
	if detached != nil {
		if detached.level.IsEmpty() {
			o.removeLevel(detached.order.Side(), detached.level)
		}
		o.release(detached.order)
	}
	return nil
}

type detachedOrder struct {
	order *domain.Order
	level *PriceLevel
	next  *list.Element
}

func (o *OrderBook) detach(id domain.OrderID) (*detachedOrder, error) {
	order, exists := o.orders[id]
	if !exists {
		return nil, ErrOrderNotFound
	}
	level := o.levelOf(order)
	if level == nil {
		return nil, ErrOrderNotFound
	}
	element, exists := level.index[id]
	if !exists || element.Value != order {
		return nil, ErrOrderNotFound
	}
	detached := &detachedOrder{order: order, level: level, next: element.Next()}
	level.orders.Remove(element)
	delete(level.index, id)
	delete(o.orders, id)
	return detached, nil
}

func (o *OrderBook) reattach(detached *detachedOrder) {
	var element *list.Element
	if detached.next == nil {
		element = detached.level.orders.PushBack(detached.order)
	} else {
		element = detached.level.orders.InsertBefore(detached.order, detached.next)
	}
	detached.level.index[detached.order.ID()] = element
	o.orders[detached.order.ID()] = detached.order
}

func (o *OrderBook) Order(id domain.OrderID) (domain.Order, bool) {
	order, exists := o.orders[id]
	if !exists {
		return domain.Order{}, false
	}
	return *order, true
}

func (o *OrderBook) stageFills(fills []Fill) ([]domain.Order, error) {
	staged := make([]domain.Order, 0, len(fills))
	seen := make(map[domain.OrderID]struct{}, len(fills))
	for _, fill := range fills {
		if _, duplicate := seen[fill.OrderID]; duplicate {
			return nil, ErrDuplicateFill
		}
		seen[fill.OrderID] = struct{}{}
		next, err := o.copyResting(fill.OrderID)
		if err != nil {
			return nil, err
		}
		if err := next.ApplyFill(fill.Quantity); err != nil {
			return nil, fmt.Errorf("fill order %d: %w", fill.OrderID, err)
		}
		staged = append(staged, next)
	}
	return staged, nil
}

func (o *OrderBook) stageCancels(
	cancels []domain.OrderID,
	seen map[domain.OrderID]struct{},
) ([]domain.Order, error) {
	staged := make([]domain.Order, 0, len(cancels))
	for _, id := range cancels {
		if _, duplicate := seen[id]; duplicate {
			return nil, ErrDuplicateCancel
		}
		seen[id] = struct{}{}
		next, err := o.copyResting(id)
		if err != nil {
			return nil, err
		}
		if err := next.Cancel(); err != nil {
			return nil, fmt.Errorf("cancel order %d: %w", id, err)
		}
		staged = append(staged, next)
	}
	return staged, nil
}

func (o *OrderBook) stageDecrements(
	decrements []Fill,
	seen map[domain.OrderID]struct{},
) ([]domain.Order, error) {
	staged := make([]domain.Order, 0, len(decrements))
	for _, decrement := range decrements {
		if _, duplicate := seen[decrement.OrderID]; duplicate {
			return nil, ErrDuplicateCancel
		}
		seen[decrement.OrderID] = struct{}{}
		next, err := o.copyResting(decrement.OrderID)
		if err != nil {
			return nil, err
		}
		if err := next.Decrement(decrement.Quantity); err != nil {
			return nil, fmt.Errorf("decrement order %d: %w", decrement.OrderID, err)
		}
		staged = append(staged, next)
	}
	return staged, nil
}

func (o *OrderBook) copyResting(id domain.OrderID) (domain.Order, error) {
	order, exists := o.orders[id]
	if !exists {
		return domain.Order{}, ErrOrderNotFound
	}
	if level := o.levelOf(order); level == nil || !level.contains(order) {
		return domain.Order{}, ErrOrderNotFound
	}
	return *order, nil
}

func (o *OrderBook) commitOrder(next domain.Order) {
	order := o.orders[next.ID()]
	*order = next
	if status := order.Status(); status != domain.OrderStatusFilled &&
		status != domain.OrderStatusCancelled {
		return
	}
	level := o.levelOf(order)
	level.removeOrder(order.ID())
	delete(o.orders, order.ID())
	if level.IsEmpty() {
		o.removeLevel(order.Side(), level)
	}
	o.release(order)
}

func (o *OrderBook) removeLevel(side domain.OrderSide, level *PriceLevel) {
	if side == domain.OrderSideBuy {
		o.removeBidLevel(level.Price().Units())
	} else {
		o.removeAskLevel(level.Price().Units())
	}
}

func (o *OrderBook) levelOf(order *domain.Order) *PriceLevel {
	price, hasPrice := order.Price()
	if !hasPrice {
		return nil
	}
	switch order.Side() {
	case domain.OrderSideBuy:
		return o.bidLevels[price.Units()]
	case domain.OrderSideSell:
		return o.askLevels[price.Units()]
	default:
		return nil
	}
}

func (o *OrderBook) CancelOrder(id domain.OrderID) error {
	order, exists := o.orders[id]
	if !exists {
		return ErrOrderNotFound
	}
	if order.Status() != domain.OrderStatusOpen &&
		order.Status() != domain.OrderStatusPartiallyFilled {
		return ErrInvalidRestingStatus
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	var level *PriceLevel
	switch order.Side() {
	case domain.OrderSideBuy:
		level = o.bidLevels[price.Units()]
	case domain.OrderSideSell:
		level = o.askLevels[price.Units()]
	default:
		return ErrInvalidOrderSide
	}
	if level == nil {
		return ErrOrderNotFound
	}
	if !level.contains(order) {
		return ErrOrderNotFound
	}
	level.removeOrder(id)
	cancelErr := order.Cancel()
	delete(o.orders, id)
	if level.IsEmpty() {
		o.removeLevel(order.Side(), level)
	}
	o.release(order)
	return cancelErr
}

func (o *OrderBook) RemoveFilledOrder(id domain.OrderID) error {
	order, exists := o.orders[id]
	if !exists {
		return ErrOrderNotFound
	}
	if order.Status() != domain.OrderStatusFilled {
		return ErrOrderNotFilled
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	var level *PriceLevel
	switch order.Side() {
	case domain.OrderSideBuy:
		level = o.bidLevels[price.Units()]
	case domain.OrderSideSell:
		level = o.askLevels[price.Units()]
	default:
		return ErrInvalidOrderSide
	}
	if level == nil {
		return ErrOrderNotFound
	}
	if !level.contains(order) {
		return ErrOrderNotFound
	}
	level.removeOrder(id)
	delete(o.orders, id)
	if level.IsEmpty() {
		o.removeLevel(order.Side(), level)
	}
	o.release(order)
	return nil
}

func (o *OrderBook) BestBid() (domain.Price, bool) {
	level, ok := o.bids.first()
	if !ok {
		return domain.Price{}, false
	}
	return level.Price(), true
}

func (o *OrderBook) BestAsk() (domain.Price, bool) {
	level, ok := o.asks.first()
	if !ok {
		return domain.Price{}, false
	}
	return level.Price(), true
}

func (o *OrderBook) AddOrder(order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
	}
	status := order.Status()
	if status != domain.OrderStatusOpen &&
		status != domain.OrderStatusPartiallyFilled {
		return ErrInvalidRestingStatus
	}
	if err := o.validateOrder(order, status); err != nil {
		return err
	}
	if order.Type() != domain.OrderTypeLimit {
		return ErrInvalidOrderType
	}
	price, hasPrice := order.Price()
	if !hasPrice {
		return ErrInvalidOrderType
	}
	owned := o.newOrder(*order)
	var err error
	if owned.Side() == domain.OrderSideBuy {
		err = o.addBid(owned, price)
	} else {
		err = o.addAsk(owned, price)
	}
	if err != nil {
		o.release(owned)
	}
	return err
}

func (o *OrderBook) removeBidLevel(priceUnits int64) {
	if level, exists := o.bidLevels[priceUnits]; exists {
		o.bids.remove(-priceUnits)
		delete(o.bidLevels, priceUnits)
		o.releaseLevel(level)
	}
}

func (o *OrderBook) removeAskLevel(priceUnits int64) {
	if level, exists := o.askLevels[priceUnits]; exists {
		o.asks.remove(priceUnits)
		delete(o.askLevels, priceUnits)
		o.releaseLevel(level)
	}
}

func (o *OrderBook) newLevel(price domain.Price) (*PriceLevel, error) {
	if last := len(o.spare) - 1; last >= 0 {
		level := o.spare[last]
		o.spare = o.spare[:last]
		level.price = price
		return level, nil
	}
	return NewPriceLevel(price)
}

func (o *OrderBook) releaseLevel(level *PriceLevel) {
	if level.IsEmpty() && len(o.spare) < maxPooled {
		o.spare = append(o.spare, level)
	}
}

func (o *OrderBook) addBid(order *domain.Order, price domain.Price) error {
	return o.addToSide(&o.bids, o.bidLevels, -price.Units(), order, price)
}

func (o *OrderBook) addAsk(order *domain.Order, price domain.Price) error {
	return o.addToSide(&o.asks, o.askLevels, price.Units(), order, price)
}

func (o *OrderBook) addToSide(
	tree *levelTree,
	levels map[int64]*PriceLevel,
	key int64,
	order *domain.Order,
	price domain.Price,
) error {
	level, exists := levels[price.Units()]
	if !exists {
		created, err := o.newLevel(price)
		if err != nil {
			return err
		}
		level = created
	}
	if err := level.addOrder(order); err != nil {
		return err
	}
	if !exists {
		tree.insert(key, level)
		levels[price.Units()] = level
	}
	o.orders[order.ID()] = order
	return nil
}

func (b *OrderBook) BestOpposingOrderSnapshot(
	side domain.OrderSide,
) (OrderSnapshot, bool) {
	var level *PriceLevel
	switch side {
	case domain.OrderSideBuy:
		level, _ = b.asks.first()
	case domain.OrderSideSell:
		level, _ = b.bids.first()
	default:
		return OrderSnapshot{}, false
	}
	order, ok := level.firstOrder()
	if !ok {
		return OrderSnapshot{}, false
	}
	return snapshotOf(order), true
}

func (o *OrderBook) CanFullyFill(incoming *domain.Order) (bool, error) {
	return o.canFullyFill(incoming, false)
}

func (o *OrderBook) CanFullyFillSkippingOwnOrders(incoming *domain.Order) (bool, error) {
	return o.canFullyFill(incoming, true)
}

func (o *OrderBook) canFullyFill(incoming *domain.Order, skipOwn bool) (bool, error) {
	if o == nil {
		return false, errors.New("order book is nil")
	}
	if incoming == nil {
		return false, ErrNilOrder
	}
	if err := o.ValidateIncomingOrder(incoming); err != nil {
		return false, err
	}
	remaining := incoming.RemainingQuantity()
	if remaining <= 0 {
		return false, nil
	}
	var opposing *levelTree
	switch incoming.Side() {
	case domain.OrderSideBuy:
		opposing = &o.asks
	case domain.OrderSideSell:
		opposing = &o.bids
	default:
		return false, ErrInvalidOrderSide
	}
	var (
		full    bool
		walkErr error
	)
	stop := func(result bool, err error) bool {
		full, walkErr = result, err
		return false
	}
	opposing.walk(func(_ int64, level *PriceLevel) bool {
		if level == nil {
			return stop(false, errors.New("nil price level in order book"))
		}
		levelPrice := level.Price()
		if maxPrice, capped := incoming.MaxPrice(); capped && levelPrice.Units() > maxPrice.Units() {
			return stop(false, nil)
		}
		if incoming.Type() == domain.OrderTypeLimit {
			limitPrice, exists := incoming.Price()
			if !exists {
				return stop(false, ErrInvalidOrderType)
			}
			if incoming.Side() == domain.OrderSideBuy &&
				levelPrice.Units() > limitPrice.Units() {
				return stop(false, nil)
			}
			if incoming.Side() == domain.OrderSideSell &&
				levelPrice.Units() < limitPrice.Units() {
				return stop(false, nil)
			}
		}
		for element := level.orders.Front(); element != nil; element = element.Next() {
			maker, ok := element.Value.(*domain.Order)
			if !ok || maker == nil {
				return stop(false, errors.New("invalid order stored in price level"))
			}
			if maker.Status() != domain.OrderStatusOpen &&
				maker.Status() != domain.OrderStatusPartiallyFilled {
				return stop(false, ErrInvalidRestingStatus)
			}
			available := maker.RemainingQuantity()
			if available <= 0 {
				return stop(false, ErrInvalidRestingStatus)
			}
			if maker.AccountID() == incoming.AccountID() {
				if skipOwn {
					continue
				}
				return stop(false, nil)
			}
			if available >= remaining {
				return stop(true, nil)
			}
			remaining -= available
		}
		return true
	})
	return full, walkErr
}
