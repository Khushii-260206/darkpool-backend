package matching

import (
	"context"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type Adjustment struct {
	Order         orderbook.OrderSnapshot
	ReleasedUnits int64
}

type ProcessResult struct {
	Trades      []domain.Trade
	Adjustments []Adjustment
}

func (e *Engine) adjustments(plan matchingPlan) ([]Adjustment, error) {
	var adjustments []Adjustment
	for _, id := range plan.Cancels {
		snapshot, resting := e.book.GetOrderSnapshot(id)
		if !resting {
			return nil, fmt.Errorf("report cancelled order %d: %w", id, orderbook.ErrOrderNotFound)
		}
		snapshot.Status = domain.OrderStatusCancelled
		adjustments = append(adjustments, Adjustment{Order: snapshot, ReleasedUnits: snapshot.RemainingQuantity})
	}
	for _, decrement := range plan.Decrements {
		order, resting := e.book.Order(decrement.OrderID)
		if !resting {
			return nil, fmt.Errorf("report reduced order %d: %w", decrement.OrderID, orderbook.ErrOrderNotFound)
		}
		if err := order.Decrement(decrement.Quantity); err != nil {
			return nil, fmt.Errorf("report reduced order %d: %w", decrement.OrderID, err)
		}
		adjustments = append(adjustments, Adjustment{Order: orderbook.SnapshotOf(order), ReleasedUnits: decrement.Quantity.Units()})
	}
	return adjustments, nil
}

func (w *Worker) SubmitDetailed(
	ctx context.Context,
	incoming *domain.Order,
	execution ExecutionMetadata,
) (ProcessResult, error) {
	if w == nil {
		return ProcessResult{}, ErrNilWorker
	}
	if ctx == nil {
		return ProcessResult{}, ErrNilContext
	}
	if incoming == nil {
		return ProcessResult{}, ErrNilOrder
	}
	var result ProcessResult
	var processErr error
	err := w.command(ctx, func(engine *Engine) {
		result, processErr = engine.ProcessDetailed(incoming, execution)
	})
	if err != nil {
		return ProcessResult{}, err
	}
	return result, processErr
}
