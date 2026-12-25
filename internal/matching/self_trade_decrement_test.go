package matching

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestEngineDecrementBoth(t *testing.T) {
	cases := []struct {
		name         string
		makers       []restingSell
		tif          domain.TimeInForce
		quantity     int64
		wantErr      error
		wantTraded   []int64
		wantMakers   []int64
		wantStatus   domain.OrderStatus
		wantQuantity int64
		wantFilled   int64
		wantResting  bool
	}{
		{"incoming smaller", []restingSell{{true, 100_000}}, domain.TimeInForceGTC, 400, nil, nil, []int64{600}, domain.OrderStatusCancelled, 400, 0, false},
		{"equal sizes", []restingSell{{true, 100_000}}, domain.TimeInForceGTC, 1000, nil, nil, []int64{0}, domain.OrderStatusCancelled, 1000, 0, false},
		{"incoming larger rests", []restingSell{{true, 100_000}}, domain.TimeInForceGTC, 1500, nil, nil, []int64{0}, domain.OrderStatusOpen, 500, 0, true},
		{"incoming larger then trades", []restingSell{{true, 100_000}, {false, 101_000}}, domain.TimeInForceGTC, 1500, nil, []int64{500}, []int64{0, 500}, domain.OrderStatusFilled, 500, 500, false},
		{"trades then decrements", []restingSell{{false, 100_000}, {true, 101_000}}, domain.TimeInForceGTC, 1300, nil, []int64{1000}, []int64{0, 700}, domain.OrderStatusCancelled, 1300, 1000, false},
		{"ioc", []restingSell{{true, 100_000}, {false, 101_000}}, domain.TimeInForceIOC, 2500, nil, []int64{1000}, []int64{0, 0}, domain.OrderStatusCancelled, 1500, 1000, false},
		{"fok needing own order", []restingSell{{true, 100_000}, {false, 101_000}}, domain.TimeInForceFOK, 1000, ErrInsufficientLiquidity, nil, []int64{1000, 1000}, domain.OrderStatusNew, 1000, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, takerAccount, otherAccount := newMatchingTestSetup(t)
			engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeDecrementBoth))
			if err != nil {
				t.Fatal(err)
			}
			var makers []*domain.Order
			for _, spec := range tc.makers {
				account := otherAccount
				if spec.own {
					account = takerAccount
				}
				maker := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, spec.price, 1000)
				addRestingOrder(t, book, maker)
				makers = append(makers, maker)
			}
			taker := newMatchingTestOrderWithTIF(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, tc.tif, 101_000, tc.quantity)

			trades, err := engine.Process(taker, newMatchingTestExecution())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Process() error = %v, want %v", err, tc.wantErr)
			}
			var traded []int64
			for _, trade := range trades {
				traded = append(traded, trade.Quantity().Units())
				if trade.MakerAccountID() == trade.TakerAccountID() {
					t.Error("wash trade recorded")
				}
			}
			if !reflect.DeepEqual(traded, tc.wantTraded) {
				t.Errorf("traded = %v, want %v", traded, tc.wantTraded)
			}
			for i, maker := range makers {
				snapshot, resting := book.GetOrderSnapshot(maker.ID())
				if resting != (tc.wantMakers[i] > 0) || snapshot.RemainingQuantity != tc.wantMakers[i] {
					t.Errorf("maker %d remaining = %d, want %d", i, snapshot.RemainingQuantity, tc.wantMakers[i])
				}
			}
			if taker.Status() != tc.wantStatus {
				t.Errorf("status = %d, want %d", taker.Status(), tc.wantStatus)
			}
			if taker.Quantity().Units() != tc.wantQuantity || taker.FilledUnits() != tc.wantFilled {
				t.Errorf("quantity, filled = %d, %d; want %d, %d",
					taker.Quantity().Units(), taker.FilledUnits(), tc.wantQuantity, tc.wantFilled)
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

func TestEngineDecrementBothIsUndoneWhenMatchingFails(t *testing.T) {
	symbol, book, takerAccount, otherAccount := newMatchingTestSetup(t)
	engine, err := NewEngine(book, WithSelfTradePrevention(SelfTradeDecrementBoth))
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []domain.AccountID{takerAccount, otherAccount, otherAccount} {
		addRestingOrder(t, book, newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 1000))
	}
	taker := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 3000)
	incomingBefore := *taker
	before := bookSnapshot(t, book)
	execution := newMatchingTestExecution()
	execution.FirstTradeID = math.MaxInt64

	if _, err := engine.Process(taker, execution); !errors.Is(err, ErrTradeIDOverflow) {
		t.Fatalf("Process() error = %v, want %v", err, ErrTradeIDOverflow)
	}
	if !reflect.DeepEqual(*taker, incomingBefore) {
		t.Errorf("incoming order changed: %+v", *taker)
	}
	if got := bookSnapshot(t, book); !reflect.DeepEqual(got, before) {
		t.Errorf("book changed:\n got %+v\nwant %+v", got, before)
	}
}
