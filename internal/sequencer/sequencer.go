package sequencer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

var (
	ErrNilSequencer           = errors.New("sequencer is nil")
	ErrNilExecutor            = errors.New("executor is nil")
	ErrInvalidState           = errors.New("sequencer state is invalid")
	ErrSequenceOverflow       = errors.New("command sequence overflow")
	ErrTradeIDOverflow        = errors.New("trade ID overflow")
	ErrTradeIDMismatch        = errors.New("executor returned trades with unexpected IDs")
	ErrInvalidExecutedAt      = errors.New("execution timestamp is required")
	ErrReferencePriceRequired = fmt.Errorf("%w: use ExecuteWithReferencePrice", matching.ErrInvalidPriceBandReference)
	ErrHalted                 = fmt.Errorf("%w: sequencer halted: state may be inconsistent with assigned IDs", matching.ErrEngineUnavailable)
)

type Executor interface {
	Submit(
		ctx context.Context,
		incoming *domain.Order,
		execution matching.ExecutionMetadata,
	) ([]domain.Trade, error)
}

type Sequencer struct {
	mu          sync.Mutex
	lastSeq     int64
	lastTradeID int64
	halted      bool
}

func New(lastSequence int64, lastTradeID domain.TradeID) (*Sequencer, error) {
	if lastSequence < 0 || lastTradeID < 0 {
		return nil, ErrInvalidState
	}

	return &Sequencer{
		lastSeq:     lastSequence,
		lastTradeID: int64(lastTradeID),
	}, nil
}

func (s *Sequencer) LastSequence() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastSeq
}

func (s *Sequencer) LastTradeID() domain.TradeID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return domain.TradeID(s.lastTradeID)
}

func (s *Sequencer) Execute(
	ctx context.Context,
	exec Executor,
	incoming *domain.Order,
	executedAt time.Time,
	takerFee int64,
	makerFee int64,
) ([]domain.Trade, error) {
	if incoming != nil &&
		incoming.Type() == domain.OrderTypeLimit &&
		incoming.Symbol().PriceBandBPS() != 0 {
		return nil, ErrReferencePriceRequired
	}

	return s.ExecuteWithReferencePrice(ctx, exec, incoming, executedAt, takerFee, makerFee, nil)
}

func (s *Sequencer) ExecuteWithReferencePrice(
	ctx context.Context,
	exec Executor,
	incoming *domain.Order,
	executedAt time.Time,
	takerFee int64,
	makerFee int64,
	referencePrice *domain.Price,
) ([]domain.Trade, error) {
	if s == nil {
		return nil, ErrNilSequencer
	}
	if exec == nil {
		return nil, ErrNilExecutor
	}
	if executedAt.IsZero() {
		return nil, ErrInvalidExecutedAt
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.halted {
		return nil, ErrHalted
	}
	if s.lastSeq == math.MaxInt64 {
		return nil, ErrSequenceOverflow
	}
	if s.lastTradeID == math.MaxInt64 {
		return nil, ErrTradeIDOverflow
	}

	seq := s.lastSeq + 1
	firstTradeID := s.lastTradeID + 1
	s.lastSeq = seq

	trades, err := exec.Submit(ctx, incoming, matching.ExecutionMetadata{
		FirstTradeID:   domain.TradeID(firstTradeID),
		Sequence:       seq,
		ExecutedAt:     executedAt,
		TakerFee:       takerFee,
		MakerFee:       makerFee,
		ReferencePrice: referencePrice,
	})

	if len(trades) == 0 && neverReachedEngine(err) {
		s.lastSeq = seq - 1
		return nil, err
	}

	if len(trades) == 0 && errors.Is(err, matching.ErrWorkerPanic) {
		s.halted = true
		return nil, fmt.Errorf("%w: %w", ErrHalted, err)
	}

	count := int64(len(trades))
	if count > math.MaxInt64-s.lastTradeID {
		s.halted = true
		return trades, ErrTradeIDOverflow
	}

	s.lastTradeID += count

	for i, trade := range trades {
		if int64(trade.ID()) != firstTradeID+int64(i) {
			s.halted = true
			return trades, fmt.Errorf("%w: trade %d has ID %d, want %d",
				ErrTradeIDMismatch, i, trade.ID(), firstTradeID+int64(i))
		}
	}

	return trades, err
}

func neverReachedEngine(err error) bool {
	return errors.Is(err, matching.ErrWorkerClosed) ||
		errors.Is(err, matching.ErrNilWorker) ||
		errors.Is(err, matching.ErrNilContext) ||
		errors.Is(err, matching.ErrNilOrder) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}
