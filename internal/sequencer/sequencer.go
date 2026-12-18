// Package sequencer assigns command sequence numbers and trade IDs.
//
// Per ADR-0002 the sequencer, not PostgreSQL, owns trade ID allocation. For
// each command it supplies the matching engine with the command sequence and
// the first trade ID; the engine derives the rest as first_trade_id +
// trade_index.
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
	ErrNilSequencer      = errors.New("sequencer is nil")
	ErrNilExecutor       = errors.New("executor is nil")
	ErrInvalidState      = errors.New("sequencer state is invalid")
	ErrSequenceOverflow  = errors.New("command sequence overflow")
	ErrTradeIDOverflow   = errors.New("trade ID overflow")
	ErrTradeIDMismatch   = errors.New("executor returned trades with unexpected IDs")
	ErrInvalidExecutedAt = errors.New("execution timestamp is required")
	ErrHalted            = errors.New("sequencer halted: engine state may be inconsistent with assigned IDs")
)

// Executor runs one command against the matching engine.
// *matching.Worker implements it.
type Executor interface {
	Submit(
		ctx context.Context,
		incoming *domain.Order,
		execution matching.ExecutionMetadata,
	) ([]domain.Trade, error)
}

// Sequencer serializes commands and allocates their sequence numbers and
// trade IDs. Every command that reaches the engine consumes exactly one
// command sequence number, even when the engine rejects it, so sequence
// numbers are gap-free in execution order. A command that never reached the
// engine (worker closed, or context cancelled while queued) releases its
// number again. Trade IDs are consumed only by trades actually produced.
//
// If the engine's state can no longer be trusted to match the IDs handed out
// (a recovered matching panic, or trades with unexpected IDs), the sequencer
// halts and refuses further commands with ErrHalted rather than risk issuing
// duplicate trade IDs. Recovery requires rebuilding state and calling New.
type Sequencer struct {
	mu          sync.Mutex
	lastSeq     int64
	lastTradeID int64
	halted      bool
}

// New creates a sequencer. For a fresh system pass 0, 0. When recovering, pass
// the highest command sequence and trade ID already assigned.
func New(lastSequence int64, lastTradeID domain.TradeID) (*Sequencer, error) {
	if lastSequence < 0 || lastTradeID < 0 {
		return nil, ErrInvalidState
	}
	return &Sequencer{
		lastSeq:     lastSequence,
		lastTradeID: int64(lastTradeID),
	}, nil
}

// LastSequence returns the most recently assigned command sequence.
func (s *Sequencer) LastSequence() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastSeq
}

// LastTradeID returns the most recently assigned trade ID.
func (s *Sequencer) LastTradeID() domain.TradeID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return domain.TradeID(s.lastTradeID)
}

// Execute assigns the next sequence number and first trade ID, runs the
// command through exec, and advances the trade ID counter by the number of
// trades produced. Commands are fully serialized: the lock is held until the
// executor returns. If the executor returns trades together with an error
// (for example a self-trade after partial fills), the trades still consume IDs.
func (s *Sequencer) Execute(
	ctx context.Context,
	exec Executor,
	incoming *domain.Order,
	executedAt time.Time,
	takerFee int64,
	makerFee int64,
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
	// The sequence is consumed from here on, whatever the outcome.
	s.lastSeq = seq

	trades, err := exec.Submit(ctx, incoming, matching.ExecutionMetadata{
		FirstTradeID: domain.TradeID(firstTradeID),
		Sequence:     seq,
		ExecutedAt:   executedAt,
		TakerFee:     takerFee,
		MakerFee:     makerFee,
	})

	if len(trades) == 0 && neverReachedEngine(err) {
		// Nothing was executed, so nobody else has seen this number.
		s.lastSeq = seq - 1
		return nil, err
	}
	if len(trades) == 0 && errors.Is(err, matching.ErrWorkerPanic) {
		// The panic may have happened after the book was mutated.
		s.halted = true
		return nil, fmt.Errorf("%w: %w", ErrHalted, err)
	}

	count := int64(len(trades))
	if count > math.MaxInt64-s.lastTradeID {
		s.halted = true
		return trades, ErrTradeIDOverflow
	}
	// Whatever the engine returned has consumed these IDs, so advance first.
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

// neverReachedEngine reports whether err means the command was dropped before
// the matching engine processed it.
func neverReachedEngine(err error) bool {
	return errors.Is(err, matching.ErrWorkerClosed) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}
