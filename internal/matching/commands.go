package matching

import (
	"context"
	"errors"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var ErrOrderNotOpen = errors.New("order is unknown or no longer open")

func (e *Engine) Cancel(id domain.OrderID, accountID domain.AccountID) (orderbook.OrderSnapshot, error) {
	if e == nil || e.book == nil {
		return orderbook.OrderSnapshot{}, ErrNilOrderBook
	}
	snapshot, exists := e.book.GetOrderSnapshot(id)
	if !exists || snapshot.AccountID != accountID {
		return orderbook.OrderSnapshot{}, ErrOrderNotOpen
	}
	if err := e.book.CancelOrder(id); err != nil {
		return orderbook.OrderSnapshot{}, err
	}
	snapshot.Status = domain.OrderStatusCancelled
	return snapshot, nil
}

func (e *Engine) SetStatus(status domain.SymbolStatus) error {
	if e == nil || e.book == nil {
		return ErrNilOrderBook
	}
	if !status.IsValid() {
		return domain.ErrInvalidSymbolStatus
	}
	if status == domain.SymbolStatusTrading && !e.book.Symbol().IsTrading() {
		return domain.ErrSymbolNotTrading
	}
	e.status = status
	return nil
}

func (w *Worker) Cancel(
	ctx context.Context,
	id domain.OrderID,
	accountID domain.AccountID,
) (orderbook.OrderSnapshot, error) {
	var snapshot orderbook.OrderSnapshot
	var cancelErr error
	err := w.command(ctx, func(engine *Engine) {
		snapshot, cancelErr = engine.Cancel(id, accountID)
	})
	if err != nil {
		return orderbook.OrderSnapshot{}, err
	}
	return snapshot, cancelErr
}

func (w *Worker) SetStatus(ctx context.Context, status domain.SymbolStatus) error {
	var statusErr error
	err := w.command(ctx, func(engine *Engine) {
		statusErr = engine.SetStatus(status)
	})
	if err != nil {
		return err
	}
	return statusErr
}
