package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidLoop = errors.New("loop needs an engine, a stamp function and a positive queue capacity")
	ErrLoopClosed  = errors.New("engine loop is closed")
	ErrLoopHalted  = errors.New("engine loop halted after a panic")
)

type StampFunc func(lastTradeID domain.TradeID) Stamp

type Result struct {
	Sequence int64
	Events   []Event
}

type request struct {
	ctx     context.Context
	command Command
	reply   chan reply
}

type reply struct {
	result Result
	err    error
}

type Loop struct {
	engine *Engine
	stamp  StampFunc
	queue  chan request
	stop   chan struct{}
	done   chan struct{}

	mu         sync.Mutex
	closing    bool
	submitters sync.WaitGroup
	shutdown   sync.Once

	lastTradeID domain.TradeID
	halted      bool
}

func NewLoop(engine *Engine, capacity int, stamp StampFunc) (*Loop, error) {
	if engine == nil || stamp == nil || capacity <= 0 {
		return nil, ErrInvalidLoop
	}
	loop := &Loop{
		engine: engine,
		stamp:  stamp,
		queue:  make(chan request, capacity),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	go loop.run()
	return loop, nil
}

func (l *Loop) Submit(ctx context.Context, command Command) (Result, error) {
	data, err := EncodeCommand(command)
	if err != nil {
		return Result{}, err
	}
	if command, err = DecodeCommand(data); err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	l.mu.Lock()
	if l.closing {
		l.mu.Unlock()
		return Result{}, ErrLoopClosed
	}
	l.submitters.Add(1)
	l.mu.Unlock()
	defer l.submitters.Done()

	pending := request{ctx: ctx, command: command, reply: make(chan reply, 1)}
	select {
	case l.queue <- pending:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-l.stop:
		return Result{}, ErrLoopClosed
	}
	answer := <-pending.reply
	return answer.result, answer.err
}

func (l *Loop) Close() {
	l.shutdown.Do(func() {
		l.mu.Lock()
		l.closing = true
		close(l.stop)
		l.mu.Unlock()

		l.submitters.Wait()
		close(l.queue)
	})
	<-l.done
}

func (l *Loop) run() {
	defer close(l.done)
	for pending := range l.queue {
		result, err := l.process(pending)
		pending.reply <- reply{result: result, err: err}
	}
}

func (l *Loop) process(pending request) (result Result, err error) {
	if l.halted {
		return Result{}, ErrLoopHalted
	}
	if err := pending.ctx.Err(); err != nil {
		return Result{}, err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			l.halted = true
			result, err = Result{}, fmt.Errorf("%w: %v", ErrLoopHalted, recovered)
		}
	}()

	stamp := l.stamp(l.lastTradeID)
	events, err := l.engine.Apply(pending.command, stamp)
	for _, event := range events {
		if event.Trade != nil {
			l.lastTradeID = event.Trade.TradeID
		}
	}
	return Result{Sequence: stamp.Sequence, Events: events}, err
}
