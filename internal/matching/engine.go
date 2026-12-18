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
	TakerFee       int64
	MakerFee       int64
	ReferencePrice *domain.Price
}

type Engine struct {
	book *orderbook.OrderBook
}

type plannedFill struct {
	MakerOrderID domain.OrderID
	Quantity     domain.Quantity
	Trade        domain.Trade
}

type matchingPlan struct {
	Fills          []plannedFill
	CancelIncoming bool
	RestIncoming   bool
}

func NewEngine(book *orderbook.OrderBook) (*Engine, error) {
	if book == nil {
		return nil, ErrNilOrderBook
	}
	return &Engine{
		book: book,
	}, nil
}

func (e *Engine) Process(
	incoming *domain.Order,
	execution ExecutionMetadata,
) ([]domain.Trade, error) {
	if e == nil || e.book == nil {
		return nil, ErrNilOrderBook
	}
	if incoming == nil {
		return nil, ErrNilOrder
	}
	if err := validateExecutionMetadata(execution); err != nil {
		return nil, err
	}
	if incoming.Status() != domain.OrderStatusNew {
		return nil, ErrInvalidOrderStatus
	}
	if !e.book.Symbol().IsTrading() {
		return nil, domain.ErrSymbolNotTrading
	}
	if incoming.Symbol() != e.book.Symbol() {
		return nil, ErrOrderSymbolMismatch
	}
	if err := e.book.ValidateIncomingOrder(incoming); err != nil {
		return nil, fmt.Errorf("validate incoming order: %w", err)
	}
	if !incoming.Side().IsValid() {
		return nil, ErrInvalidOrderSide
	}
	if !incoming.Type().IsValid() {
		return nil, ErrInvalidOrderType
	}
	if !incoming.TimeInForce().IsValid() {
		return nil, ErrInvalidOrderTIF
	}
	if incoming.PostOnly() {
		if incoming.Type() != domain.OrderTypeLimit {
			return nil, domain.ErrPostOnlyRequiresLimit
		}
		if incoming.TimeInForce() != domain.TimeInForceGTC {
			return nil, domain.ErrPostOnlyRequiresGTC
		}
	}
	if incoming.Type() == domain.OrderTypeLimit {
		price, exists := incoming.Price()
		if !exists || !price.IsValid() || price.Symbol() != incoming.Symbol() {
			return nil, ErrInvalidOrderPrice
		}
	}
	if err := validatePriceBand(incoming, execution.ReferencePrice); err != nil {
		return nil, err
	}
	if incoming.PostOnly() && e.wouldCross(incoming) {
		return nil, ErrPostOnlyWouldTrade
	}
	if incoming.TimeInForce() == domain.TimeInForceFOK {
		canFill, err := e.book.CanFullyFill(incoming)
		if err != nil {
			return nil, fmt.Errorf("check fill-or-kill liquidity: %w", err)
		}
		if !canFill {
			return nil, ErrInsufficientLiquidity
		}
	}
	plan, err := e.prepareMatchingPlan(incoming, execution)
	if err != nil {
		return nil, err
	}
	if err := incoming.Open(); err != nil {
		return nil, fmt.Errorf("open incoming order: %w", err)
	}
	trades := make([]domain.Trade, 0, len(plan.Fills))
	for _, fill := range plan.Fills {
		if err := e.book.ApplyOrderFill(fill.MakerOrderID, fill.Quantity); err != nil {
			return trades, fmt.Errorf("apply maker fill: %w", err)
		}
		if err := incoming.ApplyFill(fill.Quantity); err != nil {
			return trades, fmt.Errorf("apply incoming fill: %w", err)
		}
		trades = append(trades, fill.Trade)
	}
	if incoming.Status() == domain.OrderStatusFilled {
		return trades, nil
	}
	if plan.CancelIncoming {
		if err := incoming.Cancel(); err != nil {
			return trades, fmt.Errorf("cancel self-trading incoming order: %w", err)
		}
		return trades, ErrSelfTrade
	}
	if incoming.Type() == domain.OrderTypeMarket ||
		incoming.TimeInForce() == domain.TimeInForceIOC {
		if err := incoming.Cancel(); err != nil {
			return trades, fmt.Errorf("cancel unfilled remainder: %w", err)
		}
		return trades, nil
	}
	if plan.RestIncoming {
		if err := e.book.AddOrder(incoming); err != nil {
			return trades, fmt.Errorf("add remaining limit order to book: %w", err)
		}
	}
	return trades, nil
}

func (e *Engine) prepareMatchingPlan(
	incoming *domain.Order,
	execution ExecutionMetadata,
) (matchingPlan, error) {
	plan := matchingPlan{
		Fills: make([]plannedFill, 0),
	}
	snapshots, err := e.book.OpposingOrderSnapshots(incoming.Side())
	if err != nil {
		return plan, fmt.Errorf("get opposing order snapshots: %w", err)
	}
	simulatedIncoming := *incoming
	if err := simulatedIncoming.Open(); err != nil {
		return plan, fmt.Errorf("simulate incoming order opening: %w", err)
	}
	var tradeIndex int64
	for _, maker := range snapshots {
		if simulatedIncoming.RemainingQuantity() <= 0 {
			break
		}
		if err := validateMakerSnapshot(maker, &simulatedIncoming); err != nil {
			return plan, err
		}
		if !e.crosses(&simulatedIncoming, maker.Price) {
			break
		}
		if maker.AccountID == simulatedIncoming.AccountID() {
			plan.CancelIncoming = true
			break
		}
		fillUnits := simulatedIncoming.RemainingQuantity()
		if maker.RemainingQuantity < fillUnits {
			fillUnits = maker.RemainingQuantity
		}
		fillQuantity, err := domain.NewQuantity(simulatedIncoming.Symbol(), fillUnits)
		if err != nil {
			return plan, fmt.Errorf("create fill quantity: %w", err)
		}
		if err := e.book.ValidateOrderFill(maker.ID, fillQuantity); err != nil {
			return plan, fmt.Errorf("validate maker fill: %w", err)
		}
		if err := simulatedIncoming.ValidateFill(fillQuantity); err != nil {
			return plan, fmt.Errorf("validate incoming fill: %w", err)
		}
		tradeID, err := nextTradeID(execution.FirstTradeID, tradeIndex)
		if err != nil {
			return plan, err
		}
		trade, err := domain.NewTrade(tradeID, simulatedIncoming.Symbol(), maker.ID, maker.AccountID, simulatedIncoming.ID(), simulatedIncoming.AccountID(), simulatedIncoming.Side(), maker.Price, fillQuantity, execution.TakerFee, execution.MakerFee, execution.Sequence, tradeIndex, execution.ExecutedAt)
		if err != nil {
			return plan, fmt.Errorf("create trade: %w", err)
		}
		if err := simulatedIncoming.ApplyFill(fillQuantity); err != nil {
			return plan, fmt.Errorf("simulate incoming fill: %w", err)
		}
		plan.Fills = append(plan.Fills, plannedFill{
			MakerOrderID: maker.ID,
			Quantity:     fillQuantity,
			Trade:        trade,
		})
		tradeIndex++
	}
	if simulatedIncoming.Status() == domain.OrderStatusFilled {
		return plan, nil
	}
	if plan.CancelIncoming {
		return plan, nil
	}
	if simulatedIncoming.Type() == domain.OrderTypeMarket ||
		simulatedIncoming.TimeInForce() == domain.TimeInForceIOC {
		return plan, nil
	}
	plan.RestIncoming = true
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
	if metadata.TakerFee < 0 || metadata.MakerFee < 0 {
		return fmt.Errorf("%w: fees cannot be negative", ErrInvalidExecution)
	}
	return nil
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

func (e *Engine) wouldCross(incoming *domain.Order) bool {
	if e == nil || e.book == nil || incoming == nil {
		return false
	}
	maker, exists := e.book.BestOpposingOrder(incoming.Side())
	if !exists || maker == nil {
		return false
	}
	price, exists := maker.Price()
	if !exists {
		return false
	}
	return e.crosses(incoming, price)
}

func (e *Engine) crosses(
	incoming *domain.Order,
	bestOpposingPrice domain.Price,
) bool {
	if incoming == nil || !bestOpposingPrice.IsValid() {
		return false
	}
	if incoming.Type() == domain.OrderTypeMarket {
		return true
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
