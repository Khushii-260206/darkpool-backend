package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrInvalidLoop = errors.New("loop needs an engine, a clock and a positive queue capacity")
	ErrLoopClosed  = errors.New("engine loop is closed")
	ErrLoopHalted  = errors.New("engine loop halted after a panic")
)

type Clock func() time.Time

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
	clock  Clock
	queue  chan request
	stop   chan struct{}
	done   chan struct{}

	mu         sync.Mutex
	closing    bool
	submitters sync.WaitGroup
	shutdown   sync.Once

	halted bool
}

func NewLoop(engine *Engine, capacity int, clock Clock) (*Loop, error) {
	if engine == nil || clock == nil || capacity <= 0 {
		return nil, ErrInvalidLoop
	}
	loop := &Loop{
		engine: engine,
		clock:  clock,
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

	stamp := l.engine.nextStamp(l.clock())
	events, err := l.engine.Apply(pending.command, stamp)
	return Result{Sequence: stamp.Sequence, Events: events}, err
}
