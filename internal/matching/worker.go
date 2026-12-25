package matching

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrNilWorker            = errors.New("worker is nil")
	ErrNilEngine            = errors.New("matching engine is nil")
	ErrInvalidQueueCapacity = errors.New("queue capacity must be positive")
	ErrWorkerClosed         = errors.New("matching worker is closed")
	ErrNilContext           = errors.New("context is nil")
	ErrWorkerPanic          = errors.New("matching worker recovered from panic")
	ErrEngineUnavailable    = errors.New("matching engine is unavailable")
)

type executionRequest struct {
	ctx       context.Context
	incoming  *domain.Order
	execution ExecutionMetadata
	read      func(*orderbook.OrderBook)
	result    chan executionResult
}

type executionResult struct {
	trades []domain.Trade
	err    error
}

type Worker struct {
	engine  *Engine
	process func(*domain.Order, ExecutionMetadata) ([]domain.Trade, error)

	requests chan executionRequest
	stop     chan struct{}
	done     chan struct{}

	mu               sync.Mutex
	closing          bool
	activeSubmitters int
	submitters       sync.WaitGroup
	shutdownOnce     sync.Once
}

func NewWorker(engine *Engine, queueCapacity int) (*Worker, error) {
	if engine == nil || engine.book == nil {
		return nil, ErrNilEngine
	}
	if queueCapacity <= 0 {
		return nil, ErrInvalidQueueCapacity
	}

	worker := &Worker{
		engine:   engine,
		process:  engine.Process,
		requests: make(chan executionRequest, queueCapacity),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()
	return worker, nil
}

func (w *Worker) run() {
	defer close(w.done)

	for request := range w.requests {
		trades, err := w.processRequest(request)
		request.result <- executionResult{trades: trades, err: err}
	}
}

func (w *Worker) processRequest(request executionRequest) (trades []domain.Trade, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			trades = nil
			err = fmt.Errorf("%w: %v", ErrWorkerPanic, recovered)
		}
	}()

	if err := request.ctx.Err(); err != nil {
		return nil, err
	}

	if request.read != nil {
		request.read(w.engine.book)
		return nil, nil
	}

	return w.process(request.incoming, request.execution)
}

func (w *Worker) Submit(ctx context.Context, incoming *domain.Order, execution ExecutionMetadata) ([]domain.Trade, error) {
	if w == nil {
		return nil, ErrNilWorker
	}
	if ctx == nil {
		return nil, ErrNilContext
	}
	if incoming == nil {
		return nil, ErrNilOrder
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	result := w.do(executionRequest{
		ctx:       ctx,
		incoming:  incoming,
		execution: execution,
	})
	return result.trades, result.err
}

func (w *Worker) Depth(ctx context.Context, limit int) (orderbook.Depth, error) {
	var depth orderbook.Depth
	var depthErr error
	err := w.read(ctx, func(book *orderbook.OrderBook) {
		depth, depthErr = book.Depth(limit)
	})
	if err != nil {
		return orderbook.Depth{}, err
	}
	return depth, depthErr
}

func (w *Worker) CheckInvariants(ctx context.Context) error {
	var invariantErr error
	err := w.read(ctx, func(book *orderbook.OrderBook) {
		invariantErr = book.CheckInvariants()
	})
	if err != nil {
		return err
	}
	return invariantErr
}

func (w *Worker) read(ctx context.Context, read func(*orderbook.OrderBook)) error {
	if w == nil {
		return ErrNilWorker
	}
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.do(executionRequest{ctx: ctx, read: read}).err
}

func (w *Worker) do(request executionRequest) executionResult {
	request.result = make(chan executionResult, 1)

	w.mu.Lock()
	if w.closing {
		w.mu.Unlock()
		return executionResult{err: ErrWorkerClosed}
	}
	w.submitters.Add(1)
	w.activeSubmitters++
	w.mu.Unlock()

	defer func() {
		w.mu.Lock()
		w.activeSubmitters--
		w.mu.Unlock()
		w.submitters.Done()
	}()

	select {
	case w.requests <- request:
	case <-request.ctx.Done():
		return executionResult{err: request.ctx.Err()}
	case <-w.stop:
		return executionResult{err: ErrWorkerClosed}
	}

	return <-request.result
}

func (w *Worker) Close() error {
	if w == nil {
		return ErrNilWorker
	}

	w.shutdownOnce.Do(func() {
		w.mu.Lock()
		w.closing = true
		close(w.stop)
		w.mu.Unlock()

		w.submitters.Wait()
		close(w.requests)
	})
	<-w.done
	return nil
}
