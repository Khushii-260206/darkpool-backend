package sequencer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type Canceller interface {
	Cancel(
		ctx context.Context,
		id domain.OrderID,
		accountID domain.AccountID,
	) (orderbook.OrderSnapshot, error)
}

type StatusSetter interface {
	SetStatus(ctx context.Context, status domain.SymbolStatus) error
}

func (s *Sequencer) Cancel(
	ctx context.Context,
	target Canceller,
	id domain.OrderID,
	accountID domain.AccountID,
) (orderbook.OrderSnapshot, int64, error) {
	if s == nil {
		return orderbook.OrderSnapshot{}, 0, ErrNilSequencer
	}
	if target == nil {
		return orderbook.OrderSnapshot{}, 0, ErrNilExecutor
	}
	var snapshot orderbook.OrderSnapshot
	sequence, err := s.sequence(func() error {
		var err error
		snapshot, err = target.Cancel(ctx, id, accountID)
		return err
	})
	return snapshot, sequence, err
}

func (s *Sequencer) SetSymbolStatus(
	ctx context.Context,
	target StatusSetter,
	status domain.SymbolStatus,
) (int64, error) {
	if s == nil {
		return 0, ErrNilSequencer
	}
	if target == nil {
		return 0, ErrNilExecutor
	}
	return s.sequence(func() error {
		return target.SetStatus(ctx, status)
	})
}

type Amender interface {
	Amend(
		ctx context.Context,
		amendment matching.Amendment,
		execution matching.ExecutionMetadata,
	) (matching.AmendResult, error)
}

func (s *Sequencer) Amend(
	ctx context.Context,
	target Amender,
	amendment matching.Amendment,
	executedAt time.Time,
	takerFeeBPS int64,
	makerFeeBPS int64,
	referencePrice *domain.Price,
) (matching.AmendResult, int64, error) {
	if s == nil {
		return matching.AmendResult{}, 0, ErrNilSequencer
	}
	if target == nil {
		return matching.AmendResult{}, 0, ErrNilExecutor
	}
	if executedAt.IsZero() {
		return matching.AmendResult{}, 0, ErrInvalidExecutedAt
	}
	var result matching.AmendResult
	sequence, trades, err := s.execute(executedAt, takerFeeBPS, makerFeeBPS, referencePrice,
		func(execution matching.ExecutionMetadata) ([]domain.Trade, error) {
			var err error
			result, err = target.Amend(ctx, amendment, execution)
			return result.Trades, err
		})
	result.Trades = trades
	return result, sequence, err
}

func (s *Sequencer) sequence(run func() error) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.halted {
		return 0, ErrHalted
	}
	if s.lastSeq == math.MaxInt64 {
		return 0, ErrSequenceOverflow
	}

	seq := s.lastSeq + 1
	s.lastSeq = seq

	err := run()
	if neverReachedEngine(err) {
		s.lastSeq = seq - 1
		return 0, err
	}
	if errors.Is(err, matching.ErrWorkerPanic) {
		s.halted = true
		return seq, fmt.Errorf("%w: %w", ErrHalted, err)
	}
	return seq, err
}
