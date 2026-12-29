package matching

import (
	"context"
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type Amendment struct {
	OrderID   domain.OrderID
	AccountID domain.AccountID
	Price     domain.Price
	Quantity  domain.Quantity
}

type AmendResult struct {
	Order        orderbook.OrderSnapshot
	Trades       []domain.Trade
	Adjustments  []Adjustment
	PriorityKept bool
}

func (e *Engine) Amend(amendment Amendment, execution ExecutionMetadata) (AmendResult, error) {
	return e.AmendSettled(amendment, execution, nil)
}

func (e *Engine) AmendSettled(
	amendment Amendment,
	execution ExecutionMetadata,
	settle Settle,
) (AmendResult, error) {
	if e == nil || e.book == nil {
		return AmendResult{}, ErrNilOrderBook
	}
	if err := validateExecutionMetadata(execution); err != nil {
		return AmendResult{}, err
	}
	current, exists := e.book.Order(amendment.OrderID)
	if !exists || current.AccountID() != amendment.AccountID {
		return AmendResult{}, ErrOrderNotOpen
	}
	replacement, err := current.Replaced(amendment.Price, amendment.Quantity)
	if err != nil {
		return AmendResult{}, fmt.Errorf("amend order: %w", err)
	}

	currentPrice, _ := current.Price()
	samePrice := amendment.Price == currentPrice
	if samePrice && amendment.Quantity.Units() <= current.Quantity().Units() {
		return e.reduce(current, amendment.Quantity)
	}

	if e.status != domain.SymbolStatusTrading {
		return AmendResult{}, domain.ErrSymbolNotTrading
	}
	if err := validatePriceBand(&replacement, execution.ReferencePrice); err != nil {
		return AmendResult{}, err
	}
	if replacement.PostOnly() && e.wouldCross(&replacement) {
		return AmendResult{}, ErrPostOnlyWouldTrade
	}
	plan, err := e.prepareMatchingPlan(replacement, execution)
	if err != nil {
		return AmendResult{}, err
	}
	applied, err := e.apply(&replacement, plan, current.ID(), settle)
	if err != nil && !errors.Is(err, ErrSelfTrade) {
		return AmendResult{}, err
	}
	return AmendResult{
		Order:       e.snapshotAfterAmend(replacement),
		Trades:      applied.Trades,
		Adjustments: applied.Adjustments,
	}, err
}

func (e *Engine) reduce(current domain.Order, quantity domain.Quantity) (AmendResult, error) {
	difference := current.Quantity().Units() - quantity.Units()
	if difference > 0 {
		by, err := domain.NewQuantity(current.Symbol(), difference)
		if err != nil {
			return AmendResult{}, fmt.Errorf("create reduction quantity: %w", err)
		}
		if err := e.book.ApplyChanges(orderbook.MatchChanges{
			Decrements: []orderbook.Fill{{OrderID: current.ID(), Quantity: by}},
		}); err != nil {
			return AmendResult{}, fmt.Errorf("apply reduction: %w", err)
		}
	}
	snapshot, _ := e.book.GetOrderSnapshot(current.ID())
	return AmendResult{Order: snapshot, PriorityKept: true}, nil
}

func (e *Engine) snapshotAfterAmend(result domain.Order) orderbook.OrderSnapshot {
	if snapshot, resting := e.book.GetOrderSnapshot(result.ID()); resting {
		return snapshot
	}
	return orderbook.SnapshotOf(result)
}

func (w *Worker) Amend(
	ctx context.Context,
	amendment Amendment,
	execution ExecutionMetadata,
) (AmendResult, error) {
	var result AmendResult
	var amendErr error
	err := w.command(ctx, func(engine *Engine) {
		result, amendErr = engine.Amend(amendment, execution)
	})
	if err != nil {
		return AmendResult{}, err
	}
	return result, amendErr
}
