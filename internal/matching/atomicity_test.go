package matching

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sync/atomic"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func bookSnapshot(t *testing.T, book *orderbook.OrderBook) []orderbook.OrderSnapshot {
	t.Helper()
	if err := book.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
	var snapshots []orderbook.OrderSnapshot
	for _, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		err := book.WalkOpposingOrders(side, func(order orderbook.OrderSnapshot) (bool, error) {
			indexed, ok := book.GetOrderSnapshot(order.ID)
			if !ok || !reflect.DeepEqual(indexed, order) {
				t.Fatalf("order %d: index and price level disagree", order.ID)
			}
			snapshots = append(snapshots, order)
			return true, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return snapshots
}

func TestEngineFailureAfterKFillsLeavesBookAndOrdersUnchanged(t *testing.T) {
	const makerCount = 5
	const makerUnits = 1000

	takers := []struct {
		name      string
		orderType domain.OrderType
		tif       domain.TimeInForce
		units     int64
	}{
		{"gtc with resting remainder", domain.OrderTypeLimit, domain.TimeInForceGTC, makerCount*makerUnits + 500},
		{"gtc fully filled", domain.OrderTypeLimit, domain.TimeInForceGTC, makerCount * makerUnits},
		{"ioc", domain.OrderTypeLimit, domain.TimeInForceIOC, makerCount*makerUnits + 500},
		{"fok", domain.OrderTypeLimit, domain.TimeInForceFOK, makerCount * makerUnits},
		{"market", domain.OrderTypeMarket, domain.TimeInForceIOC, makerCount*makerUnits + 500},
	}
	sides := []struct {
		name       string
		taker      domain.OrderSide
		maker      domain.OrderSide
		prices     [makerCount]int64
		takerPrice int64
		otherPrice int64
	}{
		{"buy", domain.OrderSideBuy, domain.OrderSideSell, [makerCount]int64{100_000, 100_000, 101_000, 102_000, 102_000}, 102_000, 90_000},
		{"sell", domain.OrderSideSell, domain.OrderSideBuy, [makerCount]int64{100_000, 100_000, 99_000, 98_000, 98_000}, 98_000, 110_000},
	}

	for _, side := range sides {
		for _, taker := range takers {
			for k := int64(1); k < makerCount; k++ {
				t.Run(fmt.Sprintf("%s/%s/k=%d", side.name, taker.name, k), func(t *testing.T) {
					symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
					engine := newMatchingTestEngine(t, book)

					for _, price := range side.prices {
						addRestingOrder(t, book, newMatchingTestOrder(t, symbol, makerAccount, side.maker, domain.OrderTypeLimit, price, makerUnits))
					}
					otherAccount := domain.AccountID(atomic.AddInt64(&matchingTestAccountID, 1))
					addRestingOrder(t, book, newMatchingTestOrder(t, symbol, otherAccount, side.taker, domain.OrderTypeLimit, side.otherPrice, makerUnits))

					price := side.takerPrice
					if taker.orderType == domain.OrderTypeMarket {
						price = 0
					}
					incoming := newMatchingTestOrderWithTIF(t, symbol, takerAccount, side.taker, taker.orderType, taker.tif, price, taker.units)

					bookBefore := bookSnapshot(t, book)
					incomingBefore := *incoming

					execution := newMatchingTestExecution()
					execution.FirstTradeID = domain.TradeID(math.MaxInt64 - k + 1)

					trades, err := engine.Process(incoming, execution)
					if !errors.Is(err, ErrTradeIDOverflow) {
						t.Fatalf("Process() error = %v, want %v", err, ErrTradeIDOverflow)
					}
					if len(trades) != 0 {
						t.Fatalf("trade count = %d, want 0", len(trades))
					}
					if !reflect.DeepEqual(*incoming, incomingBefore) {
						t.Errorf("incoming order changed: %+v", *incoming)
					}
					if got := bookSnapshot(t, book); !reflect.DeepEqual(got, bookBefore) {
						t.Errorf("book changed:\n got %+v\nwant %+v", got, bookBefore)
					}

					retried := processMatchingOrder(t, engine, incoming)
					if len(retried) != makerCount {
						t.Fatalf("retry trade count = %d, want %d", len(retried), makerCount)
					}
					for i, trade := range retried {
						if trade.MakerOrderID() != bookBefore[makerIndex(bookBefore, side.maker)+i].ID {
							t.Errorf("retry trade %d maker = %d, priority was not preserved", i, trade.MakerOrderID())
						}
						if got := trade.Quantity().Units(); got != makerUnits {
							t.Errorf("retry trade %d quantity = %d, want %d", i, got, makerUnits)
						}
					}
				})
			}
		}
	}
}

func makerIndex(snapshots []orderbook.OrderSnapshot, side domain.OrderSide) int {
	for i, snapshot := range snapshots {
		if snapshot.Side == side {
			return i
		}
	}
	return len(snapshots)
}
