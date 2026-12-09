package matching

import (
	"errors"
	"fmt"
	"math"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrNilOrder              = errors.New("incoming order is nil")
	ErrNilOrderBook          = errors.New("order book is nil")
	ErrInvalidOrderStatus    = errors.New("incoming order must be NEW")
	ErrOrderSymbolMismatch   = errors.New("incoming order symbol does not match order book")
	ErrInvalidOrderSide      = errors.New("incoming order side is invalid")
	ErrInvalidOrderType      = errors.New("incoming order type is invalid")
	ErrInvalidOrderPrice     = errors.New("limit order price is missing or invalid")
	ErrInvalidOrderTIF       = errors.New("order time in force is invalid")
	ErrInvalidExecution      = errors.New("execution metadata is invalid")
	ErrInvalidMakerOrder     = errors.New("resting order is invalid")
	ErrSelfTrade             = errors.New("self-trading is not permitted")
	ErrPostOnlyWouldTrade    = errors.New("post-only order would immediately execute")
	ErrInsufficientLiquidity = errors.New("insufficient liquidity for fill-or-kill order")
	ErrTradeIDOverflow       = errors.New("trade ID overflow")
	ErrTradeSequence         = errors.New("trade sequence is invalid")
)

type ExecutionMetadata struct {
	FirstTradeID domain.TradeID
	Sequence     int64
	ExecutedAt   time.Time
	TakerFee     int64
	MakerFee     int64
}

type Engine struct {
	book *orderbook.OrderBook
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
	if err := e.book.ValidateIncomingOrder(incoming); err != nil {
		return nil, fmt.Errorf("validate incoming order: %w", err)
	}
	if incoming.Symbol() != e.book.Symbol() {
		return nil, ErrOrderSymbolMismatch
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
	if incoming.Type() == domain.OrderTypeLimit {
		price, exists := incoming.Price()
		if !exists ||
			!price.IsValid() ||
			price.Symbol() != incoming.Symbol() {
			return nil, ErrInvalidOrderPrice
		}
	}
	if incoming.Type() == domain.OrderTypeMarket && incoming.PostOnly() {
		return nil, ErrInvalidOrderTIF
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
	if err := incoming.Open(); err != nil {
		return nil, fmt.Errorf("open incoming order: %w", err)
	}
	trades := make([]domain.Trade, 0)
	var tradeIndex int64
	for incoming.RemainingQuantity() > 0 {
		maker, exists := e.book.BestOpposingOrder(incoming.Side())
		if !exists {
			break
		}
		if err := validateMakerOrder(maker, incoming); err != nil {
			return trades, err
		}
		makerPrice, _ := maker.Price()
		if !e.crosses(incoming, makerPrice) {
			break
		}
		if maker.AccountID() == incoming.AccountID() {
			if err := incoming.Cancel(); err != nil {
				return trades, fmt.Errorf("cancel self-trading incoming order: %w", err)
			}
			return trades, ErrSelfTrade
		}
		fillUnits := incoming.RemainingQuantity()
		if maker.RemainingQuantity() < fillUnits {
			fillUnits = maker.RemainingQuantity()
		}
		fillQuantity, err := domain.NewQuantity(incoming.Symbol(), fillUnits)
		if err != nil {
			return trades, fmt.Errorf("create fill quantity: %w", err)
		}
		tradeID, err := nextTradeID(execution.FirstTradeID, tradeIndex)
		if err != nil {
			return trades, err
		}
		trade, err := domain.NewTrade(
			tradeID,
			incoming.Symbol(),
			maker.ID(),
			maker.AccountID(),
			incoming.ID(),
			incoming.AccountID(),
			incoming.Side(),
			makerPrice,
			fillQuantity,
			execution.TakerFee,
			execution.MakerFee,
			execution.Sequence,
			tradeIndex,
			execution.ExecutedAt,
		)
		if err != nil {
			return trades, fmt.Errorf("create trade: %w", err)
		}
		if err := maker.ValidateFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("validate maker fill: %w", err)
		}
		if err := incoming.ValidateFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("validate incoming fill: %w", err)
		}
		if err := maker.ApplyFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("apply maker fill: %w", err)
		}
		if err := incoming.ApplyFill(fillQuantity); err != nil {
			return trades, fmt.Errorf("apply incoming fill: %w", err)
		}
		trades = append(trades, trade)
		tradeIndex++
		if maker.Status() == domain.OrderStatusFilled {
			if err := e.book.RemoveFilledOrder(maker.ID()); err != nil {
				return trades, fmt.Errorf("remove filled maker order: %w", err)
			}
		}
	}
	if incoming.Status() == domain.OrderStatusFilled {
		return trades, nil
	}
	if incoming.Type() == domain.OrderTypeMarket ||
		incoming.TimeInForce() == domain.TimeInForceIOC {
		if err := incoming.Cancel(); err != nil {
			return trades, fmt.Errorf("cancel unfilled remainder: %w", err)
		}
		return trades, nil
	}
	if err := e.book.AddOrder(incoming); err != nil {
		return trades, fmt.Errorf("add remaining limit order to book: %w", err)
	}
	return trades, nil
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

func validateMakerOrder(
	maker *domain.Order,
	incoming *domain.Order,
) error {
	if maker == nil || incoming == nil {
		return ErrInvalidMakerOrder
	}
	if maker.Status() != domain.OrderStatusOpen &&
		maker.Status() != domain.OrderStatusPartiallyFilled {
		return ErrInvalidMakerOrder
	}
	if maker.Type() != domain.OrderTypeLimit {
		return ErrInvalidMakerOrder
	}
	if !maker.Side().IsValid() ||
		maker.Side() == incoming.Side() {
		return ErrInvalidMakerOrder
	}
	if maker.Symbol() != incoming.Symbol() {
		return ErrInvalidMakerOrder
	}
	makerPrice, exists := maker.Price()
	if !exists ||
		!makerPrice.IsValid() ||
		makerPrice.Symbol() != maker.Symbol() {
		return ErrInvalidMakerOrder
	}
	remaining := maker.RemainingQuantity()
	if remaining <= 0 {
		return ErrInvalidMakerOrder
	}
	if _, err := domain.NewQuantity(maker.Symbol(), remaining); err != nil {
		return ErrInvalidMakerOrder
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
