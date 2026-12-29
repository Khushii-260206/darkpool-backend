package matching

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrNilOrder                  = errors.New("incoming order is nil")
	ErrNilOrderBook              = errors.New("order book is nil")
	ErrInvalidOrderStatus        = errors.New("incoming order must be NEW")
	ErrOrderSymbolMismatch       = errors.New("incoming order symbol does not match order book")
	ErrInvalidOrderSide          = errors.New("incoming order side is invalid")
	ErrInvalidOrderType          = errors.New("incoming order type is invalid")
	ErrInvalidOrderPrice         = errors.New("limit order price is missing or invalid")
	ErrInvalidOrderTIF           = errors.New("order time in force is invalid")
	ErrInvalidExecution          = errors.New("execution metadata is invalid")
	ErrInvalidMakerOrder         = errors.New("resting order is invalid")
	ErrSelfTrade                 = errors.New("self-trading is not permitted")
	ErrPostOnlyWouldTrade        = errors.New("post-only order would immediately execute")
	ErrInsufficientLiquidity     = errors.New("insufficient liquidity for fill-or-kill order")
	ErrTradeIDOverflow           = errors.New("trade ID overflow")
	ErrTradeSequence             = errors.New("trade sequence is invalid")
	ErrInvalidPriceBandReference = errors.New("price band reference price is missing or invalid")
	ErrPriceOutsideBand          = errors.New("limit order price is outside the configured price band")
)

type ExecutionMetadata struct {
	FirstTradeID   domain.TradeID
	Sequence       int64
	ExecutedAt     time.Time
	TakerFeeBPS    int64
	MakerFeeBPS    int64
	ReferencePrice *domain.Price
}

type Engine struct {
	book                *orderbook.OrderBook
	selfTradePrevention SelfTradePrevention
	status              domain.SymbolStatus
}

type Outcome struct {
	Trades      []domain.Trade
	Adjustments []Adjustment
	Incoming    orderbook.OrderSnapshot
}

type Settle func(Outcome) error

type matchingPlan struct {
	Fills          []orderbook.Fill
	Trades         []domain.Trade
	Cancels        []domain.OrderID
	Decrements     []orderbook.Fill
	Incoming       domain.Order
	CancelIncoming bool
}

func NewEngine(book *orderbook.OrderBook, options ...EngineOption) (*Engine, error) {
	if book == nil {
		return nil, ErrNilOrderBook
	}
	engine := &Engine{
		book:   book,
		status: book.Symbol().Status(),
	}
	for _, option := range options {
		option(engine)
	}
	if !engine.selfTradePrevention.IsValid() {
		return nil, ErrInvalidSelfTradePrevention
	}
	return engine, nil
}

func (e *Engine) Process(
	incoming *domain.Order,
	execution ExecutionMetadata,
) ([]domain.Trade, error) {
	result, err := e.ProcessDetailed(incoming, execution)
	return result.Trades, err
}

func (e *Engine) ProcessDetailed(
	incoming *domain.Order,
	execution ExecutionMetadata,
) (ProcessResult, error) {
	return e.ProcessSettled(incoming, execution, nil)
}

func (e *Engine) ProcessSettled(
	incoming *domain.Order,
	execution ExecutionMetadata,
	settle Settle,
) (ProcessResult, error) {
	if e == nil || e.book == nil {
		return ProcessResult{}, ErrNilOrderBook
	}
	if incoming == nil {
		return ProcessResult{}, ErrNilOrder
	}
	if err := validateExecutionMetadata(execution); err != nil {
		return ProcessResult{}, err
	}
	if incoming.Status() != domain.OrderStatusNew {
		return ProcessResult{}, ErrInvalidOrderStatus
	}
	if e.status != domain.SymbolStatusTrading {
		return ProcessResult{}, domain.ErrSymbolNotTrading
	}
	if incoming.Symbol() != e.book.Symbol() {
		return ProcessResult{}, ErrOrderSymbolMismatch
	}
	if err := e.book.ValidateIncomingOrder(incoming); err != nil {
		return ProcessResult{}, fmt.Errorf("validate incoming order: %w", err)
	}
	if !incoming.Side().IsValid() {
		return ProcessResult{}, ErrInvalidOrderSide
	}
	if !incoming.Type().IsValid() {
		return ProcessResult{}, ErrInvalidOrderType
	}
	if !incoming.TimeInForce().IsValid() {
		return ProcessResult{}, ErrInvalidOrderTIF
	}
	if incoming.PostOnly() {
		if incoming.Type() != domain.OrderTypeLimit {
			return ProcessResult{}, domain.ErrPostOnlyRequiresLimit
		}
		if incoming.TimeInForce() != domain.TimeInForceGTC {
			return ProcessResult{}, domain.ErrPostOnlyRequiresGTC
		}
	}
	if incoming.Type() == domain.OrderTypeLimit {
		price, exists := incoming.Price()
		if !exists || !price.IsValid() || price.Symbol() != incoming.Symbol() {
			return ProcessResult{}, ErrInvalidOrderPrice
		}
	}
	if err := validatePriceBand(incoming, execution.ReferencePrice); err != nil {
		return ProcessResult{}, err
	}
	if incoming.PostOnly() && e.wouldCross(incoming) {
		return ProcessResult{}, ErrPostOnlyWouldTrade
	}
	if incoming.TimeInForce() == domain.TimeInForceFOK {
		canFill, err := e.canFullyFill(incoming)
		if err != nil {
			return ProcessResult{}, fmt.Errorf("check fill-or-kill liquidity: %w", err)
		}
		if !canFill {
			return ProcessResult{}, ErrInsufficientLiquidity
		}
	}
	taker := *incoming
	if err := taker.Open(); err != nil {
		return ProcessResult{}, fmt.Errorf("simulate incoming order opening: %w", err)
	}
	plan, err := e.prepareMatchingPlan(taker, execution)
	if err != nil {
		return ProcessResult{}, err
	}
	return e.apply(incoming, plan, 0, settle)
}

func (e *Engine) apply(
	incoming *domain.Order,
	plan matchingPlan,
	replaces domain.OrderID,
	settle Settle,
) (ProcessResult, error) {
	result := plan.Incoming
	var resting *domain.Order
	var outcome error
	switch {
	case result.Status().IsTerminal():
	case plan.CancelIncoming:
		if err := result.Cancel(); err != nil {
			return ProcessResult{}, fmt.Errorf("cancel self-trading incoming order: %w", err)
		}
		outcome = ErrSelfTrade
	case result.Type() == domain.OrderTypeMarket ||
		result.TimeInForce() == domain.TimeInForceIOC:
		if err := result.Cancel(); err != nil {
			return ProcessResult{}, fmt.Errorf("cancel unfilled remainder: %w", err)
		}
	default:
		resting = &result
	}
	adjustments, err := e.adjustments(plan)
	if err != nil {
		return ProcessResult{}, err
	}
	if settle != nil {
		if err := settle(Outcome{Trades: plan.Trades, Adjustments: adjustments, Incoming: orderbook.SnapshotOf(result)}); err != nil {
			return ProcessResult{}, fmt.Errorf("settle match: %w", err)
		}
	}
	if err := e.book.ApplyChanges(orderbook.MatchChanges{
		Fills:      plan.Fills,
		Cancels:    plan.Cancels,
		Decrements: plan.Decrements,
		Resting:    resting,
		Replaces:   replaces,
	}); err != nil {
		return ProcessResult{}, fmt.Errorf("apply match: %w", err)
	}
	*incoming = result
	return ProcessResult{Trades: plan.Trades, Adjustments: adjustments}, outcome
}

func (e *Engine) prepareMatchingPlan(
	incoming domain.Order,
	execution ExecutionMetadata,
) (matchingPlan, error) {
	plan := matchingPlan{
		Fills:    make([]orderbook.Fill, 0),
		Trades:   make([]domain.Trade, 0),
		Incoming: incoming,
	}
	taker := &plan.Incoming
	var tradeIndex int64
	err := e.book.WalkOpposingOrders(taker.Side(), func(maker orderbook.OrderSnapshot) (bool, error) {
		if taker.Status().IsTerminal() || taker.RemainingQuantity() <= 0 {
			return false, nil
		}
		if err := validateMakerSnapshot(maker, taker); err != nil {
			return false, err
		}
		if !e.crosses(taker, maker.Price) {
			return false, nil
		}
		if maker.AccountID == taker.AccountID() {
			switch e.selfTradePrevention {
			case SelfTradeCancelNewest:
				plan.CancelIncoming = true
				return false, nil
			case SelfTradeCancelOldest:
				plan.Cancels = append(plan.Cancels, maker.ID)
				return true, nil
			case SelfTradeDecrementBoth:
				return plan.decrementBoth(maker)
			default:
				return false, ErrInvalidSelfTradePrevention
			}
		}
		fillUnits := min(taker.RemainingQuantity(), maker.RemainingQuantity)
		fillQuantity, err := domain.NewQuantity(taker.Symbol(), fillUnits)
		if err != nil {
			return false, fmt.Errorf("create fill quantity: %w", err)
		}
		if err := e.book.ValidateOrderFill(maker.ID, fillQuantity); err != nil {
			return false, fmt.Errorf("validate maker fill: %w", err)
		}
		tradeID, err := nextTradeID(execution.FirstTradeID, tradeIndex)
		if err != nil {
			return false, err
		}
		takerFee, makerFee, err := tradeFees(maker.Price, fillQuantity, execution)
		if err != nil {
			return false, fmt.Errorf("calculate trade fees: %w", err)
		}
		trade, err := domain.NewTrade(tradeID, taker.Symbol(), maker.ID, maker.AccountID, taker.ID(), taker.AccountID(), taker.Side(), maker.Price, fillQuantity, takerFee, makerFee, execution.Sequence, tradeIndex, execution.ExecutedAt)
		if err != nil {
			return false, fmt.Errorf("create trade: %w", err)
		}
		if err := taker.ApplyFill(fillQuantity); err != nil {
			return false, fmt.Errorf("simulate incoming fill: %w", err)
		}
		plan.Fills = append(plan.Fills, orderbook.Fill{OrderID: maker.ID, Quantity: fillQuantity})
		plan.Trades = append(plan.Trades, trade)
		tradeIndex++
		return true, nil
	})
	if err != nil {
		return plan, fmt.Errorf("walk opposing orders: %w", err)
	}
	return plan, nil
}

func validateMakerSnapshot(
	maker orderbook.OrderSnapshot,
	incoming *domain.Order,
) error {
	if incoming == nil {
		return ErrInvalidMakerOrder
	}
	if maker.Status != domain.OrderStatusOpen && maker.Status != domain.OrderStatusPartiallyFilled {
		return ErrInvalidMakerOrder
	}
	if maker.Type != domain.OrderTypeLimit {
		return ErrInvalidMakerOrder
	}
	if !maker.Side.IsValid() || maker.Side == incoming.Side() {
		return ErrInvalidMakerOrder
	}
	if maker.Symbol != incoming.Symbol() {
		return ErrInvalidMakerOrder
	}
	if !maker.HasPrice || !maker.Price.IsValid() || maker.Price.Symbol() != maker.Symbol {
		return ErrInvalidMakerOrder
	}
	if maker.RemainingQuantity <= 0 {
		return ErrInvalidMakerOrder
	}
	if _, err := domain.NewQuantity(
		maker.Symbol,
		maker.RemainingQuantity,
	); err != nil {
		return ErrInvalidMakerOrder
	}
	return nil
}

func validateExecutionMetadata(metadata ExecutionMetadata) error {
	if !metadata.FirstTradeID.IsValid() {
		return fmt.Errorf("%w: invalid first trade ID", ErrInvalidExecution)
	}
	if metadata.Sequence <= 0 {
		return ErrTradeSequence
	}
	if metadata.ExecutedAt.IsZero() {
		return fmt.Errorf("%w: execution timestamp is required", ErrInvalidExecution)
	}
	for _, bps := range []int64{metadata.TakerFeeBPS, metadata.MakerFeeBPS} {
		if bps < 0 || bps > domain.MaxFeeBPS {
			return fmt.Errorf("%w: %w", ErrInvalidExecution, domain.ErrInvalidFeeRate)
		}
	}
	return nil
}

func tradeFees(
	price domain.Price,
	quantity domain.Quantity,
	execution ExecutionMetadata,
) (int64, int64, error) {
	notional, err := domain.QuoteNotional(price, quantity)
	if err != nil {
		return 0, 0, err
	}
	taker, err := domain.Fee(notional, execution.TakerFeeBPS)
	if err != nil {
		return 0, 0, err
	}
	maker, err := domain.Fee(notional, execution.MakerFeeBPS)
	if err != nil {
		return 0, 0, err
	}
	return taker.Units(), maker.Units(), nil
}

func nextTradeID(
	firstID domain.TradeID,
	tradeIndex int64,
) (domain.TradeID, error) {
	base := int64(firstID)
	if tradeIndex < 0 ||
		base <= 0 ||
		tradeIndex > math.MaxInt64-base {
		return 0, ErrTradeIDOverflow
	}
	id := domain.TradeID(base + tradeIndex)
	if !id.IsValid() {
		return 0, ErrTradeIDOverflow
	}
	return id, nil
}

func (e *Engine) canFullyFill(incoming *domain.Order) (bool, error) {
	if e.selfTradePrevention == SelfTradeCancelOldest {
		return e.book.CanFullyFillSkippingOwnOrders(incoming)
	}
	return e.book.CanFullyFill(incoming)
}

func (e *Engine) wouldCross(incoming *domain.Order) bool {
	if e == nil || e.book == nil || incoming == nil {
		return false
	}
	maker, exists := e.book.BestOpposingOrderSnapshot(incoming.Side())
	if !exists || !maker.HasPrice {
		return false
	}
	return e.crosses(incoming, maker.Price)
}

func (e *Engine) crosses(
	incoming *domain.Order,
	bestOpposingPrice domain.Price,
) bool {
	if incoming == nil || !bestOpposingPrice.IsValid() {
		return false
	}
	if incoming.Type() == domain.OrderTypeMarket {
		maxPrice, capped := incoming.MaxPrice()
		return !capped || bestOpposingPrice.Units() <= maxPrice.Units()
	}
	limitPrice, exists := incoming.Price()
	if !exists || !limitPrice.IsValid() {
		return false
	}
	switch incoming.Side() {
	case domain.OrderSideBuy:
		return limitPrice.Units() >= bestOpposingPrice.Units()
	case domain.OrderSideSell:
		return limitPrice.Units() <= bestOpposingPrice.Units()
	default:
		return false
	}
}

func validatePriceBand(
	incoming *domain.Order,
	referencePrice *domain.Price,
) error {
	if incoming.Type() != domain.OrderTypeLimit {
		return nil
	}

	bps := incoming.Symbol().PriceBandBPS()
	if bps == 0 {
		return nil
	}

	if referencePrice == nil ||
		!referencePrice.IsValid() ||
		referencePrice.Units() <= 0 ||
		referencePrice.Symbol() != incoming.Symbol() {
		return ErrInvalidPriceBandReference
	}

	orderPrice, _ := incoming.Price()
	price := uint64(orderPrice.Units())
	reference := uint64(referencePrice.Units())

	lowerMultiplier := uint64(10_000 - bps)
	upperMultiplier := uint64(10_000 + bps)

	if !productGreaterThanOrEqual(
		price, 10_000,
		reference, lowerMultiplier,
	) {
		return ErrPriceOutsideBand
	}

	if !productLessThanOrEqual(
		price, 10_000,
		reference, upperMultiplier,
	) {
		return ErrPriceOutsideBand
	}

	return nil
}

func productGreaterThanOrEqual(
	a, b, c, d uint64,
) bool {
	aHigh, aLow := bits.Mul64(a, b)
	cHigh, cLow := bits.Mul64(c, d)

	return aHigh > cHigh ||
		(aHigh == cHigh && aLow >= cLow)
}

func productLessThanOrEqual(
	a, b, c, d uint64,
) bool {
	aHigh, aLow := bits.Mul64(a, b)
	cHigh, cLow := bits.Mul64(c, d)

	return aHigh < cHigh ||
		(aHigh == cHigh && aLow <= cLow)
}
