package sequencer

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var testTime = time.Date(2026, time.December, 17, 10, 0, 0, 0, time.UTC)

type fakeExecutor struct {
	calls  int
	last   matching.ExecutionMetadata
	trades []domain.Trade
	err    error
}

func (f *fakeExecutor) Submit(
	_ context.Context,
	_ *domain.Order,
	execution matching.ExecutionMetadata,
) ([]domain.Trade, error) {
	f.calls++
	f.last = execution
	return f.trades, f.err
}

func testSymbol(t *testing.T) domain.Symbol {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbol("BTC-USD", base, quote, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	return symbol
}

func limitOrder(
	t *testing.T,
	symbol domain.Symbol,
	id int64,
	account int64,
	side domain.OrderSide,
	price int64,
	qty int64,
) *domain.Order {
	t.Helper()
	p, err := domain.NewPrice(symbol, price)
	if err != nil {
		t.Fatal(err)
	}
	q, err := domain.NewQuantity(symbol, qty)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(
		domain.OrderID(id), "client-"+domain.OrderID(id).String(),
		domain.AccountID(account), symbol, side,
		domain.OrderTypeLimit, domain.TimeInForceGTC,
		&p, q, false, id, testTime,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestNewRejectsNegativeState(t *testing.T) {
	if _, err := New(-1, 0); !errors.Is(err, ErrInvalidState) {
		t.Errorf("negative sequence: got %v", err)
	}
	if _, err := New(0, -1); !errors.Is(err, ErrInvalidState) {
		t.Errorf("negative trade ID: got %v", err)
	}
}

func TestExecuteAssignsSequenceAndFirstTradeID(t *testing.T) {
	seq, err := New(41, 99)
	if err != nil {
		t.Fatal(err)
	}
	exec := &fakeExecutor{}
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 3, 4); err != nil {
		t.Fatal(err)
	}
	if exec.last.Sequence != 42 || exec.last.FirstTradeID != 100 {
		t.Errorf("metadata = seq %d first trade %d, want 42 and 100",
			exec.last.Sequence, exec.last.FirstTradeID)
	}
	if exec.last.TakerFee != 3 || exec.last.MakerFee != 4 || !exec.last.ExecutedAt.Equal(testTime) {
		t.Errorf("fees or timestamp not forwarded: %+v", exec.last)
	}
	if seq.LastSequence() != 42 || seq.LastTradeID() != 99 {
		t.Errorf("state = %d, %d; want 42, 99 (no trades produced)",
			seq.LastSequence(), seq.LastTradeID())
	}
}

func TestExecuteConsumesSequenceOnError(t *testing.T) {
	seq, _ := New(0, 0)
	boom := errors.New("boom")
	exec := &fakeExecutor{err: boom}
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if seq.LastSequence() != 1 {
		t.Errorf("sequence = %d, want 1", seq.LastSequence())
	}
	exec.err = nil
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); err != nil {
		t.Fatal(err)
	}
	if exec.last.Sequence != 2 {
		t.Errorf("second command sequence = %d, want 2", exec.last.Sequence)
	}
}

func TestExecuteValidatesArguments(t *testing.T) {
	seq, _ := New(0, 0)
	var nilSeq *Sequencer
	if _, err := nilSeq.Execute(context.Background(), &fakeExecutor{}, nil, testTime, 0, 0); !errors.Is(err, ErrNilSequencer) {
		t.Errorf("nil sequencer: got %v", err)
	}
	if _, err := seq.Execute(context.Background(), nil, nil, testTime, 0, 0); !errors.Is(err, ErrNilExecutor) {
		t.Errorf("nil executor: got %v", err)
	}
	if _, err := seq.Execute(context.Background(), &fakeExecutor{}, nil, time.Time{}, 0, 0); !errors.Is(err, ErrInvalidExecutedAt) {
		t.Errorf("zero time: got %v", err)
	}
	if seq.LastSequence() != 0 {
		t.Errorf("invalid calls must not consume a sequence, got %d", seq.LastSequence())
	}
}

func TestExecuteOverflow(t *testing.T) {
	exec := &fakeExecutor{}

	seq, _ := New(math.MaxInt64, 0)
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrSequenceOverflow) {
		t.Errorf("sequence overflow: got %v", err)
	}
	seq, _ = New(0, domain.TradeID(math.MaxInt64))
	if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, ErrTradeIDOverflow) {
		t.Errorf("trade ID overflow: got %v", err)
	}
	if exec.calls != 0 {
		t.Errorf("executor must not run on overflow, ran %d times", exec.calls)
	}
}

func TestExecuteWithMatchingWorker(t *testing.T) {
	symbol := testSymbol(t)
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := matching.NewWorker(engine, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = worker.Close() }()

	seq, _ := New(0, 0)
	ctx := context.Background()
	run := func(o *domain.Order) []domain.Trade {
		t.Helper()
		trades, err := seq.Execute(ctx, worker, o, testTime, 0, 0)
		if err != nil {
			t.Fatalf("execute order %d: %v", o.ID(), err)
		}
		return trades
	}

	if got := run(limitOrder(t, symbol, 1, 10, domain.OrderSideSell, 100, 5)); len(got) != 0 {
		t.Fatalf("unexpected trades: %d", len(got))
	}
	run(limitOrder(t, symbol, 2, 11, domain.OrderSideSell, 101, 5))

	trades := run(limitOrder(t, symbol, 3, 12, domain.OrderSideBuy, 101, 10))
	if len(trades) != 2 {
		t.Fatalf("got %d trades, want 2", len(trades))
	}
	for i, trade := range trades {
		if trade.ID() != domain.TradeID(i+1) {
			t.Errorf("trade %d ID = %d, want %d", i, trade.ID(), i+1)
		}
		if trade.Sequence() != 3 || trade.TradeIndex() != int64(i) {
			t.Errorf("trade %d seq/index = %d/%d, want 3/%d",
				i, trade.Sequence(), trade.TradeIndex(), i)
		}
	}
	if seq.LastSequence() != 3 || seq.LastTradeID() != 2 {
		t.Fatalf("state = %d, %d; want 3, 2", seq.LastSequence(), seq.LastTradeID())
	}

	run(limitOrder(t, symbol, 4, 10, domain.OrderSideSell, 100, 1))
	trades = run(limitOrder(t, symbol, 5, 12, domain.OrderSideBuy, 100, 1))
	if len(trades) != 1 || trades[0].ID() != 3 || trades[0].Sequence() != 5 {
		t.Fatalf("got %+v, want one trade with ID 3 and sequence 5", trades)
	}
}

func TestExecuteWithReferencePriceForwardsReferencePrice(t *testing.T) {
	symbol := testSymbol(t)
	reference, err := domain.NewPrice(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}
	seq, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	exec := &fakeExecutor{}
	_, err = seq.ExecuteWithReferencePrice(context.Background(), exec, nil, testTime, 3, 4, &reference)
	if err != nil {
		t.Fatalf("ExecuteWithReferencePrice() error = %v", err)
	}
	if exec.last.ReferencePrice == nil {
		t.Fatal("reference price was not forwarded")
	}
	if exec.last.ReferencePrice.Units() != reference.Units() {
		t.Errorf("reference price = %d, want %d", exec.last.ReferencePrice.Units(), reference.Units())
	}
	if exec.last.Sequence != 1 {
		t.Errorf("sequence = %d, want 1", exec.last.Sequence)
	}
}

func TestPriceBandRejectionConsumesSequenceButNoTradeIDs(t *testing.T) {
	base, _ := domain.NewAsset("BTC", "Bitcoin", 0)
	quote, _ := domain.NewAsset("USD", "US Dollar", 2)
	symbol, err := domain.NewSymbolWithConfig("BTC-USD", base, quote, 1, 1, domain.SymbolConfig{
		MinQuantity:  1,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 100,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := matching.NewWorker(engine, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = worker.Close() }()

	reference, err := domain.NewPrice(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := New(0, 0)
	order := limitOrder(t, symbol, 1, 10, domain.OrderSideBuy, 1200, 5)
	trades, err := seq.ExecuteWithReferencePrice(context.Background(), worker, order, testTime, 0, 0, &reference)
	if !errors.Is(err, matching.ErrPriceOutsideBand) {
		t.Fatalf("error = %v, want %v", err, matching.ErrPriceOutsideBand)
	}
	if len(trades) != 0 {
		t.Fatalf("trades = %d, want 0", len(trades))
	}
	if seq.LastSequence() != 1 || seq.LastTradeID() != 0 {
		t.Fatalf("state = %d, %d; want 1, 0", seq.LastSequence(), seq.LastTradeID())
	}
}

func TestExecuteRejectsBandedSymbolWithoutReferencePrice(t *testing.T) {
	base, _ := domain.NewAsset("BTC", "Bitcoin", 0)
	quote, _ := domain.NewAsset("USD", "US Dollar", 2)
	symbol, err := domain.NewSymbolWithConfig("BTC-USD", base, quote, 1, 1, domain.SymbolConfig{
		MinQuantity:  1,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 100,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := New(0, 0)
	exec := &fakeExecutor{}
	order := limitOrder(t, symbol, 1, 10, domain.OrderSideBuy, 1000, 5)
	_, err = seq.Execute(context.Background(), exec, order, testTime, 0, 0)
	if !errors.Is(err, ErrReferencePriceRequired) {
		t.Fatalf("error = %v, want %v", err, ErrReferencePriceRequired)
	}
	if exec.calls != 0 || seq.LastSequence() != 0 {
		t.Fatalf("calls = %d, sequence = %d; want 0, 0", exec.calls, seq.LastSequence())
	}
}

func TestExecuteAllowsMarketOrderOnBandedSymbol(t *testing.T) {
	base, _ := domain.NewAsset("BTC", "Bitcoin", 0)
	quote, _ := domain.NewAsset("USD", "US Dollar", 2)
	symbol, err := domain.NewSymbolWithConfig("BTC-USD", base, quote, 1, 1, domain.SymbolConfig{
		MinQuantity:  1,
		MaxQuantity:  1_000_000,
		PriceBandBPS: 100,
		Status:       domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 5)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(1, "client", 1, symbol, domain.OrderSideBuy, domain.OrderTypeMarket, domain.TimeInForceIOC, nil, quantity, false, 1, testTime)
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := New(0, 0)
	exec := &fakeExecutor{}
	if _, err := seq.Execute(context.Background(), exec, &order, testTime, 0, 0); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if exec.calls != 1 {
		t.Errorf("calls = %d, want 1", exec.calls)
	}
}

func TestExecuteDoesNotConsumeSequenceWhenEngineNotReached(t *testing.T) {
	for _, cause := range []error{matching.ErrNilOrder, matching.ErrNilContext, matching.ErrNilWorker} {
		seq, _ := New(0, 0)
		exec := &fakeExecutor{err: cause}
		if _, err := seq.Execute(context.Background(), exec, nil, testTime, 0, 0); !errors.Is(err, cause) {
			t.Fatalf("error = %v, want %v", err, cause)
		}
		if seq.LastSequence() != 0 {
			t.Errorf("%v: sequence = %d, want 0", cause, seq.LastSequence())
		}
	}
}

func TestSequencerErrorsHaveRejectCodes(t *testing.T) {
	cases := map[error]matching.RejectCode{
		ErrReferencePriceRequired: matching.RejectPriceBandReferenceMissing,
		ErrHalted:                 matching.RejectEngineUnavailable,
	}
	for err, want := range cases {
		if got := matching.RejectCodeFor(err); got != want {
			t.Errorf("RejectCodeFor(%v) = %q, want %q", err, got, want)
		}
	}
}
