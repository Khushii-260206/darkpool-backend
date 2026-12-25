package matching

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

type restingSell struct {
	own   bool
	price int64
}

func TestEngineCancelOldest(t *testing.T) {
	const units = int64(1000)

	cases := []struct {
		name        string
		makers      []restingSell
		orderType   domain.OrderType
		tif         domain.TimeInForce
		quantity    int64
		wantErr     error
		wantTraded  []int
		wantRemoved []int
		wantStatus  domain.OrderStatus
		wantResting bool
	}{
		{"own order ahead of external", []restingSell{{true, 100_000}, {false, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceGTC, units, nil, []int{1}, []int{0, 1}, domain.OrderStatusFilled, false},
		{"own order between externals", []restingSell{{false, 99_000}, {true, 100_000}, {false, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceGTC, 2 * units, nil, []int{0, 2}, []int{0, 1, 2}, domain.OrderStatusFilled, false},
		{"several own orders then rest", []restingSell{{true, 100_000}, {true, 100_000}, {true, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceGTC, units, nil, nil, []int{0, 1, 2}, domain.OrderStatusOpen, true},
		{"own order behind the fill", []restingSell{{false, 100_000}, {true, 100_000}}, domain.OrderTypeLimit, domain.TimeInForceGTC, units, nil, []int{0}, []int{0}, domain.OrderStatusFilled, false},
		{"own order beyond the limit", []restingSell{{false, 100_000}, {true, 102_000}}, domain.OrderTypeLimit, domain.TimeInForceGTC, 2 * units, nil, []int{0}, []int{0}, domain.OrderStatusPartiallyFilled, true},
		{"ioc", []restingSell{{true, 100_000}, {false, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceIOC, 2 * units, nil, []int{1}, []int{0, 1}, domain.OrderStatusCancelled, false},
		{"market", []restingSell{{true, 100_000}, {false, 101_000}}, domain.OrderTypeMarket, domain.TimeInForceIOC, 2 * units, nil, []int{1}, []int{0, 1}, domain.OrderStatusCancelled, false},
		{"market against only own orders", []restingSell{{true, 100_000}}, domain.OrderTypeMarket, domain.TimeInForceIOC, units, nil, nil, []int{0}, domain.OrderStatusCancelled, false},
		{"fok fills past own order", []restingSell{{true, 100_000}, {false, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceFOK, units, nil, []int{1}, []int{0, 1}, domain.OrderStatusFilled, false},
		{"fok short without own quantity", []restingSell{{true, 100_000}, {false, 101_000}}, domain.OrderTypeLimit, domain.TimeInForceFOK, 2 * units, ErrInsufficientLiquidity, nil, nil, domain.OrderStatusNew, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, takerAccount, otherAccount := newMatchingTestSetup(t)
			engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeCancelOldest))
			if err != nil {
				t.Fatal(err)
			}
			var makers []*domain.Order
			for _, spec := range tc.makers {
				account := otherAccount
				if spec.own {
					account = takerAccount
				}
				maker := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, spec.price, units)
				addRestingOrder(t, book, maker)
				makers = append(makers, maker)
			}
			limit := int64(101_000)
			if tc.orderType == domain.OrderTypeMarket {
				limit = 0
			}
			taker := newMatchingTestOrderWithTIF(t, symbol, takerAccount, domain.OrderSideBuy, tc.orderType, tc.tif, limit, tc.quantity)

			trades, err := engine.Process(taker, newMatchingTestExecution())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Process() error = %v, want %v", err, tc.wantErr)
			}
			var traded []domain.OrderID
			for _, trade := range trades {
				traded = append(traded, trade.MakerOrderID())
				if trade.MakerAccountID() == trade.TakerAccountID() {
					t.Error("wash trade recorded")
				}
			}
			var wantTraded []domain.OrderID
			for _, i := range tc.wantTraded {
				wantTraded = append(wantTraded, makers[i].ID())
			}
			if !reflect.DeepEqual(traded, wantTraded) {
				t.Errorf("traded makers = %v, want %v", traded, wantTraded)
			}
			removed := make(map[int]bool)
			for _, i := range tc.wantRemoved {
				removed[i] = true
			}
			for i, maker := range makers {
				if _, resting := book.GetOrderSnapshot(maker.ID()); resting == removed[i] {
					t.Errorf("maker %d resting = %v, want %v", i, resting, !removed[i])
				}
			}
			if taker.Status() != tc.wantStatus {
				t.Errorf("status = %d, want %d", taker.Status(), tc.wantStatus)
			}
			if _, resting := book.GetOrderSnapshot(taker.ID()); resting != tc.wantResting {
				t.Errorf("incoming resting = %v, want %v", resting, tc.wantResting)
			}
			if err := book.CheckInvariants(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestEngineCancelOldestIsUndoneWhenMatchingFails(t *testing.T) {
	symbol, book, takerAccount, otherAccount := newMatchingTestSetup(t)
	engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeCancelOldest))
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []domain.AccountID{takerAccount, otherAccount, otherAccount} {
		addRestingOrder(t, book, newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 1000))
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 2000)
	before := bookSnapshot(t, book)
	execution := newMatchingTestExecution()
	execution.FirstTradeID = math.MaxInt64

	if _, err := engine.Process(taker, execution); !errors.Is(err, ErrTradeIDOverflow) {
		t.Fatalf("Process() error = %v, want %v", err, ErrTradeIDOverflow)
	}
	if got := bookSnapshot(t, book); !reflect.DeepEqual(got, before) {
		t.Errorf("book changed:\n got %+v\nwant %+v", got, before)
	}
}
