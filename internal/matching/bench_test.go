package matching

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type benchBook struct {
	symbol domain.Symbol
	book   *orderbook.OrderBook
	engine *Engine
	nextID domain.OrderID
}

func newBenchBook(b *testing.B) *benchBook {
	b.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		b.Fatal(err)
	}
	quote, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		b.Fatal(err)
	}
	symbol, err := domain.NewSymbol("BTC-USD", base, quote, 1, 1)
	if err != nil {
		b.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		b.Fatal(err)
	}
	engine, err := NewEngine(book)
	if err != nil {
		b.Fatal(err)
	}
	return &benchBook{symbol: symbol, book: book, engine: engine}
}

func (bb *benchBook) order(b *testing.B, account domain.AccountID, side domain.OrderSide, tif domain.TimeInForce, price, quantity int64) domain.Order {
	b.Helper()
	bb.nextID++
	p, err := domain.NewPrice(bb.symbol, price)
	if err != nil {
		b.Fatal(err)
	}
	q, err := domain.NewQuantity(bb.symbol, quantity)
	if err != nil {
		b.Fatal(err)
	}
	order, err := domain.NewOrder(bb.nextID, "bench", account, bb.symbol, side, domain.OrderTypeLimit, tif, &p, q, false, 1, matchingTestTime)
	if err != nil {
		b.Fatal(err)
	}
	return order
}

func (bb *benchBook) process(b *testing.B, template domain.Order) {
	order := template
	if _, err := bb.engine.Process(&order, benchExecution); err != nil {
		b.Fatal(err)
	}
}

func (bb *benchBook) cancel(b *testing.B, order domain.Order) {
	if _, err := bb.engine.Cancel(order.ID(), order.AccountID()); err != nil {
		b.Fatal(err)
	}
}

var benchExecution = ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: matchingTestTime}

func BenchmarkRestAndCancel(b *testing.B) {
	bb := newBenchBook(b)
	order := bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
	b.ReportAllocs()
	for b.Loop() {
		bb.process(b, order)
		bb.cancel(b, order)
	}
}

func BenchmarkMatchOneToOne(b *testing.B) {
	bb := newBenchBook(b)
	maker := bb.order(b, 1, domain.OrderSideSell, domain.TimeInForceGTC, 100, 1)
	taker := bb.order(b, 2, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
	b.ReportAllocs()
	for b.Loop() {
		bb.process(b, maker)
		bb.process(b, taker)
	}
}

func BenchmarkSweepLevels(b *testing.B) {
	for _, levels := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("levels=%d", levels), func(b *testing.B) {
			bb := newBenchBook(b)
			makers := []domain.Order{}
			for i := range levels {
				makers = append(makers, bb.order(b, 1, domain.OrderSideSell, domain.TimeInForceGTC, int64(100+i), 1))
			}
			taker := bb.order(b, 2, domain.OrderSideBuy, domain.TimeInForceIOC, int64(100+levels), int64(levels))
			b.ReportAllocs()
			for b.Loop() {
				for _, maker := range makers {
					bb.process(b, maker)
				}
				bb.process(b, taker)
			}
		})
	}
}

func BenchmarkRestBehindLevels(b *testing.B) {
	for _, levels := range []int{10, 100, 1000, 10000} {
		b.Run(fmt.Sprintf("levels=%d", levels), func(b *testing.B) {
			bb := newBenchBook(b)
			for i := range levels {
				bb.process(b, bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, int64(100_000-i), 1))
			}
			worst := bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, int64(100_000-levels), 1)
			b.ReportAllocs()
			for b.Loop() {
				bb.process(b, worst)
				bb.cancel(b, worst)
			}
		})
	}
}

func BenchmarkRestInQueue(b *testing.B) {
	for _, orders := range []int{10, 100, 1000, 10000} {
		b.Run(fmt.Sprintf("orders=%d", orders), func(b *testing.B) {
			bb := newBenchBook(b)
			for range orders {
				bb.process(b, bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1))
			}
			last := bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
			b.ReportAllocs()
			for b.Loop() {
				bb.process(b, last)
				bb.cancel(b, last)
			}
		})
	}
}

func BenchmarkAmendReprice(b *testing.B) {
	bb := newBenchBook(b)
	order := bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
	bb.process(b, order)
	quantity := order.Quantity()
	prices := [2]domain.Price{}
	for i := range prices {
		price, err := domain.NewPrice(bb.symbol, int64(101-i))
		if err != nil {
			b.Fatal(err)
		}
		prices[i] = price
	}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		amendment := Amendment{OrderID: order.ID(), AccountID: 1, Price: prices[i%2], Quantity: quantity}
		if _, err := bb.engine.Amend(amendment, benchExecution); err != nil {
			b.Fatal(err)
		}
		i++
	}
}

func BenchmarkWorkerMatchOneToOne(b *testing.B) {
	bb := newBenchBook(b)
	worker, err := NewWorker(bb.engine, 64)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = worker.Close() }()
	maker := bb.order(b, 1, domain.OrderSideSell, domain.TimeInForceGTC, 100, 1)
	taker := bb.order(b, 2, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		for _, template := range []domain.Order{maker, taker} {
			order := template
			if _, err := worker.Submit(ctx, &order, benchExecution); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkLatencyOneToOne(b *testing.B) {
	bb := newBenchBook(b)
	for i := range 100 {
		bb.process(b, bb.order(b, 1, domain.OrderSideSell, domain.TimeInForceGTC, int64(101+i), 10))
		bb.process(b, bb.order(b, 1, domain.OrderSideBuy, domain.TimeInForceGTC, int64(99-i%99), 10))
	}
	maker := bb.order(b, 1, domain.OrderSideSell, domain.TimeInForceGTC, 100, 1)
	taker := bb.order(b, 2, domain.OrderSideBuy, domain.TimeInForceGTC, 100, 1)
	samples := make([]time.Duration, 0, 200_000)
	for b.Loop() {
		bb.process(b, maker)
		order := taker
		start := time.Now()
		_, err := bb.engine.Process(&order, benchExecution)
		elapsed := time.Since(start)
		if err != nil {
			b.Fatal(err)
		}
		if len(samples) < cap(samples) {
			samples = append(samples, elapsed)
		}
	}
	slices.Sort(samples)
	for name, percentile := range map[string]int{"p50-ns": 500, "p99-ns": 990, "p99.9-ns": 999} {
		b.ReportMetric(float64(samples[(len(samples)-1)*percentile/1000].Nanoseconds()), name)
	}
}
