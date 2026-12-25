package matching

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestNewEngineSelfTradePreventionMode(t *testing.T) {
	_, book, _, _ := newMatchingTestSetup(t)

	engine, err := NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	if engine.selfTradePrevention != SelfTradeCancelNewest {
		t.Errorf("default mode = %d, want cancel newest", engine.selfTradePrevention)
	}
	if _, err := NewEngine(book, WithSelfTradePrevention(SelfTradeCancelNewest)); err != nil {
		t.Errorf("NewEngine() error = %v", err)
	}
	if _, err := NewEngine(book, WithSelfTradePrevention(SelfTradePrevention(99))); !errors.Is(err, ErrInvalidSelfTradePrevention) {
		t.Errorf("NewEngine() error = %v, want %v", err, ErrInvalidSelfTradePrevention)
	}
}

func TestEngineCancelNewest(t *testing.T) {
	const price, better, units = int64(100_000), int64(99_000), int64(1000)

	cases := []struct {
		name          string
		externalFirst bool
		orderType     domain.OrderType
		tif           domain.TimeInForce
		quantity      int64
		wantErr       error
		wantTrades    int
		wantFilled    int64
		wantStatus    domain.OrderStatus
	}{
		{"gtc own order first", false, domain.OrderTypeLimit, domain.TimeInForceGTC, 2 * units, ErrSelfTrade, 0, 0, domain.OrderStatusCancelled},
		{"gtc after partial fill", true, domain.OrderTypeLimit, domain.TimeInForceGTC, 2 * units, ErrSelfTrade, 1, units, domain.OrderStatusCancelled},
		{"ioc after partial fill", true, domain.OrderTypeLimit, domain.TimeInForceIOC, 2 * units, ErrSelfTrade, 1, units, domain.OrderStatusCancelled},
		{"market after partial fill", true, domain.OrderTypeMarket, domain.TimeInForceIOC, 2 * units, ErrSelfTrade, 1, units, domain.OrderStatusCancelled},
		{"filled before reaching own order", true, domain.OrderTypeLimit, domain.TimeInForceGTC, units, nil, 1, units, domain.OrderStatusFilled},
		{"fok filled before reaching own order", true, domain.OrderTypeLimit, domain.TimeInForceFOK, units, nil, 1, units, domain.OrderStatusFilled},
		{"fok needing own order", true, domain.OrderTypeLimit, domain.TimeInForceFOK, 2 * units, ErrInsufficientLiquidity, 0, 0, domain.OrderStatusNew},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			symbol, book, takerAccount, otherAccount := newMatchingTestSetup(t)
			own := newMatchingTestOrder(t, symbol, takerAccount, domain.OrderSideSell, domain.OrderTypeLimit, price, units)
			addRestingOrder(t, book, own)
			behindPrice := price + 1000
			if tc.externalFirst {
				behindPrice = better
			}
			external := newMatchingTestOrder(t, symbol, otherAccount, domain.OrderSideSell, domain.OrderTypeLimit, behindPrice, units)
			addRestingOrder(t, book, external)
			engine := newMatchingTestEngine(t, book)

			limit := price + 1000
			if tc.orderType == domain.OrderTypeMarket {
				limit = 0
			}
			taker := newMatchingTestOrderWithTIF(t, symbol, takerAccount, domain.OrderSideBuy, tc.orderType, tc.tif, limit, tc.quantity)

			trades, err := engine.Process(taker, newMatchingTestExecution())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Process() error = %v, want %v", err, tc.wantErr)
			}
			if len(trades) != tc.wantTrades {
				t.Fatalf("trade count = %d, want %d", len(trades), tc.wantTrades)
			}
			for _, trade := range trades {
				if trade.MakerOrderID() != external.ID() || trade.MakerAccountID() == trade.TakerAccountID() {
					t.Errorf("unexpected trade against order %d", trade.MakerOrderID())
				}
			}
			if taker.FilledUnits() != tc.wantFilled {
				t.Errorf("filled = %d, want %d", taker.FilledUnits(), tc.wantFilled)
			}
			if taker.Status() != tc.wantStatus {
				t.Errorf("status = %d, want %d", taker.Status(), tc.wantStatus)
			}
			if _, resting := book.GetOrderSnapshot(taker.ID()); resting {
				t.Error("incoming order must not rest")
			}
			snapshot, exists := book.GetOrderSnapshot(own.ID())
			if !exists || snapshot.RemainingQuantity != units || snapshot.Status != domain.OrderStatusOpen {
				t.Errorf("own resting order changed: %+v", snapshot)
			}
			if err := book.CheckInvariants(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestEnginePostOnlyAgainstOwnOrderIsPostOnlyRejection(t *testing.T) {
	symbol, book, account, _ := newMatchingTestSetup(t)
	addRestingOrder(t, book, newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 1000))
	engine := newMatchingTestEngine(t, book)

	price, err := domain.NewPrice(symbol, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 1000)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.NewOrder(1, "post-only", account, symbol, domain.OrderSideBuy, domain.OrderTypeLimit, domain.TimeInForceGTC, &price, quantity, true, 1, matchingTestTime)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Process(&order, newMatchingTestExecution()); !errors.Is(err, ErrPostOnlyWouldTrade) {
		t.Errorf("Process() error = %v, want %v", err, ErrPostOnlyWouldTrade)
	}
	if order.Status() != domain.OrderStatusNew {
		t.Errorf("status = %d, want NEW", order.Status())
	}
}
