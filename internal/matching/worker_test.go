package matching

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestNewWorker(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 100)
	if err != nil {
		t.Fatalf("NewWorker() error = %v", err)
	}
	if worker == nil {
		t.Fatal("NewWorker() returned nil")
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewWorkerRejectsNilEngine(t *testing.T) {
	worker, err := NewWorker(nil, 100)
	if !errors.Is(err, ErrNilEngine) {
		t.Errorf("error = %v, want %v", err, ErrNilEngine)
	}
	if worker != nil {
		t.Error("expected nil worker")
	}
}

func TestNewWorkerRejectsInvalidQueueCapacity(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	for _, capacity := range []int{0, -1} {
		worker, err := NewWorker(engine, capacity)
		if !errors.Is(err, ErrInvalidQueueCapacity) {
			t.Errorf("capacity %d: error = %v", capacity, err)
		}
		if worker != nil {
			t.Errorf("capacity %d: expected nil worker", capacity)
		}
	}
}

func TestWorkerRejectsNilOrder(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()
	_, err = worker.Submit(context.Background(), nil, newMatchingTestExecution())
	if !errors.Is(err, ErrNilOrder) {
		t.Errorf("Submit() error = %v, want %v", err, ErrNilOrder)
	}
}

func TestWorkerRejectsNilContext(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 10)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := worker.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	var nilCtx context.Context
	_, err = worker.Submit(nilCtx, new(domain.Order), ExecutionMetadata{})
	if !errors.Is(err, ErrNilContext) {
		t.Errorf("Submit() error = %v, want %v", err, ErrNilContext)
	}
}

func TestWorkerProcessesSubmission(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()
	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	trades, err := worker.Submit(context.Background(), order, newMatchingTestExecution())
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if len(trades) != 0 {
		t.Errorf("trades = %d, want 0", len(trades))
	}
	if order.Status() != domain.OrderStatusOpen {
		t.Errorf("status = %v, want OPEN", order.Status())
	}
	if _, exists := book.GetOrderSnapshot(order.ID()); !exists {
		t.Error("submitted order was not added to the order book")
	}
}

func TestWorkerProcessesConcurrentSubmissions(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()
	const orderCount = 20
	orders := make([]*domain.Order, orderCount)
	for i := range orders {
		orders[i] = newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	}
	var wg sync.WaitGroup
	errs := make(chan error, orderCount)
	for _, order := range orders {
		wg.Add(1)
		go func(order *domain.Order) {
			defer wg.Done()
			_, err := worker.Submit(context.Background(), order, newMatchingTestExecution())
			if err != nil {
				errs <- err
			}
		}(order)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Submit() error = %v", err)
	}

	for _, order := range orders {
		if order.Status() != domain.OrderStatusOpen {
			t.Errorf("order %d status = %v, want OPEN", order.ID(), order.Status())
		}
		if _, exists := book.GetOrderSnapshot(order.ID()); !exists {
			t.Errorf("order %d missing from order book", order.ID())
		}
	}
}

func TestWorkerProcessesRequestsInFIFOOrder(t *testing.T) {
	processed := make(chan *domain.Order, 3)
	worker := &Worker{
		process: func(order *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			processed <- order
			return nil, nil
		},
		requests: make(chan executionRequest, 3),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	orders := []*domain.Order{{}, {}, {}}
	for _, order := range orders {
		worker.requests <- executionRequest{
			ctx:      context.Background(),
			incoming: order,
			result:   make(chan executionResult, 1),
		}
	}

	for i, expected := range orders {
		actual := <-processed
		if actual != expected {
			t.Errorf("request %d processed out of order", i)
		}
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerAppliesBackpressureWhenQueueIsFull(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			startOnce.Do(func() { close(started) })
			<-release
			return nil, nil
		},
		requests: make(chan executionRequest, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}
	<-started

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}

	ctx, cancel := context.WithCancel(context.Background())
	submitResult := make(chan error, 1)

	go func() {
		_, err := worker.Submit(ctx, new(domain.Order), ExecutionMetadata{})
		submitResult <- err
	}()

	deadline := time.After(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	for {
		worker.mu.Lock()
		registered := worker.activeSubmitters > 0
		worker.mu.Unlock()

		if registered {
			break
		}

		select {
		case <-deadline:
			t.Fatal("Submit() did not register")
		case <-ticker.C:
		}
	}

	select {
	case err := <-submitResult:
		t.Fatalf("Submit() returned while queue was full: %v", err)
	default:
	}

	cancel()

	select {
	case err := <-submitResult:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Submit() error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not unblock Submit()")
	}

	close(release)

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerSkipsCancelledQueuedRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			calls++
			if calls == 1 {
				close(started)
				<-release
			}
			return nil, nil
		},
		requests: make(chan executionRequest, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}
	<-started

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)

	go func() {
		_, err := worker.Submit(ctx, new(domain.Order), ExecutionMetadata{})
		result <- err
	}()

	deadline := time.After(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	for len(worker.requests) != 1 {
		select {
		case <-deadline:
			t.Fatal("request was not enqueued")
		case <-ticker.C:
		}
	}

	cancel()
	close(release)

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Submit() error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("Submit() did not return after queued request was skipped")
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("process calls = %d, want 1", calls)
	}
}

func TestWorkerWaitsForResultAfterProcessingStarts(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			close(started)
			<-release
			return nil, nil
		},
		requests: make(chan executionRequest, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)

	go func() {
		_, err := worker.Submit(ctx, new(domain.Order), ExecutionMetadata{})
		result <- err
	}()

	<-started
	cancel()

	select {
	case err := <-result:
		t.Fatalf("Submit() returned before processing finished: %v", err)
	default:
	}

	close(release)

	select {
	case err := <-result:
		if err != nil {
			t.Errorf("Submit() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Submit() did not return after processing finished")
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerRecoversFromProcessingPanic(t *testing.T) {
	var calls int

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			calls++
			if calls == 1 {
				panic("simulated matching panic")
			}
			return nil, nil
		},
		requests: make(chan executionRequest, 2),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	_, err := worker.Submit(context.Background(), new(domain.Order), ExecutionMetadata{})
	if !errors.Is(err, ErrWorkerPanic) {
		t.Errorf("first Submit() error = %v, want %v", err, ErrWorkerPanic)
	}

	_, err = worker.Submit(context.Background(), new(domain.Order), ExecutionMetadata{})
	if err != nil {
		t.Errorf("second Submit() error = %v, want nil", err)
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerCloseDrainsAcceptedRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	processed := make(chan struct{}, 2)

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			processed <- struct{}{}
			if len(processed) == 1 {
				close(started)
				<-release
			}
			return nil, nil
		},
		requests: make(chan executionRequest, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}
	<-started

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- worker.Close()
	}()

	select {
	case <-worker.stop:
	case <-time.After(time.Second):
		t.Fatal("Close() did not initiate shutdown")
	}

	close(release)

	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close() did not finish draining accepted requests")
	}

	if len(processed) != 2 {
		t.Errorf("processed requests = %d, want 2", len(processed))
	}
}

func TestWorkerRejectsSubmissionAfterClose(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 10)
	if err != nil {
		t.Fatal(err)
	}

	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}

	order := newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	_, err = worker.Submit(context.Background(), order, newMatchingTestExecution())
	if !errors.Is(err, ErrWorkerClosed) {
		t.Errorf("error = %v, want %v", err, ErrWorkerClosed)
	}
}

func TestWorkerCloseUnblocksSubmitterWhenQueueIsFull(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once

	worker := &Worker{
		process: func(_ *domain.Order, _ ExecutionMetadata) ([]domain.Trade, error) {
			startOnce.Do(func() { close(started) })
			<-release
			return nil, nil
		},
		requests: make(chan executionRequest, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}

	go worker.run()

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}
	<-started

	worker.requests <- executionRequest{
		ctx:      context.Background(),
		incoming: new(domain.Order),
		result:   make(chan executionResult, 1),
	}

	submitResult := make(chan error, 1)
	go func() {
		_, err := worker.Submit(context.Background(), new(domain.Order), ExecutionMetadata{})
		submitResult <- err
	}()

	deadline := time.After(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	for {
		worker.mu.Lock()
		registered := worker.activeSubmitters > 0
		worker.mu.Unlock()

		if registered {
			break
		}

		select {
		case <-deadline:
			t.Fatal("Submit() did not register")
		case <-ticker.C:
		}
	}

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- worker.Close()
	}()

	select {
	case err := <-submitResult:
		if !errors.Is(err, ErrWorkerClosed) {
			t.Errorf("Submit() error = %v, want %v", err, ErrWorkerClosed)
		}
	case <-time.After(time.Second):
		t.Fatal("Close() did not unblock Submit()")
	}

	close(release)

	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close() did not finish")
	}
}

func TestWorkerSupportsConcurrentCloseCalls(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 10)
	if err != nil {
		t.Fatal(err)
	}

	const closeCount = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, closeCount)

	for range closeCount {
		wg.Go(func() {
			<-start
			errs <- worker.Close()
		})
	}

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Close() error = %v", err)
		}
	}
}

func TestWorkerHandlesConcurrentSubmitAndClose(t *testing.T) {
	symbol, book, _, account := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	worker, err := NewWorker(engine, 2)
	if err != nil {
		t.Fatal(err)
	}

	const orderCount = 20
	orders := make([]*domain.Order, orderCount)
	for i := range orders {
		orders[i] = newMatchingTestOrder(t, symbol, account, domain.OrderSideBuy, domain.OrderTypeLimit, 60_000_000_000, 100)
	}

	start := make(chan struct{})
	errs := make([]error, orderCount)
	var wg sync.WaitGroup

	for i, order := range orders {
		wg.Add(1)
		go func(i int, order *domain.Order) {
			defer wg.Done()
			<-start
			_, errs[i] = worker.Submit(context.Background(), order, newMatchingTestExecution())
		}(i, order)
	}

	closeResult := make(chan error, 1)
	go func() {
		<-start
		closeResult <- worker.Close()
	}()

	close(start)
	wg.Wait()

	if err := <-closeResult; err != nil {
		t.Fatalf("concurrent Close() error = %v", err)
	}

	for i, order := range orders {
		_, inBook := book.GetOrderSnapshot(order.ID())
		switch {
		case errs[i] == nil:
			if !inBook || order.Status() != domain.OrderStatusOpen {
				t.Errorf("accepted order %d: in book %v, status %v", order.ID(), inBook, order.Status())
			}
		case errors.Is(errs[i], ErrWorkerClosed):
			if inBook || order.Status() != domain.OrderStatusNew {
				t.Errorf("rejected order %d: in book %v, status %v", order.ID(), inBook, order.Status())
			}
		default:
			t.Errorf("concurrent Submit() error = %v, want nil or ErrWorkerClosed", errs[i])
		}
	}
}
