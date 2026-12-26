package matching

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

const (
	bookEmpty = iota
	bookNotCrossing
	bookPartial
	bookExact
	bookDeeper
)

var bookNames = [...]string{"empty book", "not crossing", "partial", "exact", "deeper"}

type outcome struct {
	err    error
	status domain.OrderStatus
	filled int64
	rests  bool
}

func TestScenarioOrderTypeAndTIF(t *testing.T) {
	const (
		limit  = domain.OrderTypeLimit
		market = domain.OrderTypeMarket
		gtc    = domain.TimeInForceGTC
		ioc    = domain.TimeInForceIOC
		fok    = domain.TimeInForceFOK

		open      = domain.OrderStatusOpen
		partial   = domain.OrderStatusPartiallyFilled
		filled    = domain.OrderStatusFilled
		cancelled = domain.OrderStatusCancelled
		untouched = domain.OrderStatusNew
	)
	rest := outcome{status: open, rests: true}
	dropped := outcome{status: cancelled}
	partThenRest := outcome{status: partial, filled: 200, rests: true}
	partThenDrop := outcome{status: cancelled, filled: 200}
	full := outcome{status: filled, filled: 500}
	noLiquidity := outcome{err: ErrInsufficientLiquidity, status: untouched}
	wouldTrade := outcome{err: ErrPostOnlyWouldTrade, status: untouched}

	cases := []struct {
		name      string
		orderType domain.OrderType
		tif       domain.TimeInForce
		postOnly  bool
		want      [5]outcome
	}{
		{"limit GTC", limit, gtc, false, [5]outcome{rest, rest, partThenRest, full, full}},
		{"limit IOC", limit, ioc, false, [5]outcome{dropped, dropped, partThenDrop, full, full}},
		{"limit FOK", limit, fok, false, [5]outcome{noLiquidity, noLiquidity, noLiquidity, full, full}},
		{"limit GTC post-only", limit, gtc, true, [5]outcome{rest, rest, wouldTrade, wouldTrade, wouldTrade}},
		{"market IOC", market, ioc, false, [5]outcome{dropped, full, partThenDrop, full, full}},
		{"market FOK", market, fok, false, [5]outcome{noLiquidity, full, noLiquidity, full, full}},
	}
	for _, side := range []domain.OrderSide{domain.OrderSideBuy, domain.OrderSideSell} {
		sideName, makerSide, worse := "buy", domain.OrderSideSell, int64(101_000)
		if side == domain.OrderSideSell {
			sideName, makerSide, worse = "sell", domain.OrderSideBuy, 99_000
		}
		for _, tc := range cases {
			for liquidity, want := range tc.want {
				t.Run(sideName+"/"+tc.name+"/"+bookNames[liquidity], func(t *testing.T) {
					symbol, book, makerAccount, takerAccount := newMatchingTestSetup(t)
					engine := newMatchingTestEngine(t, book)
					var maker *domain.Order
					if liquidity != bookEmpty {
						price, quantity := int64(100_000), [...]int64{0, 500, 200, 500, 800}[liquidity]
						if liquidity == bookNotCrossing {
							price = worse
						}
						maker = newMatchingTestOrder(t, symbol, makerAccount, makerSide, limit, price, quantity)
						processMatchingOrder(t, engine, maker)
					}
					taker := scenarioOrder(t, symbol, takerAccount, side, tc.orderType, tc.tif, tc.postOnly)

					trades, err := engine.Process(taker, newMatchingTestExecution())
					if !errors.Is(err, want.err) {
						t.Fatalf("error = %v, want %v", err, want.err)
					}
					var traded int64
					for _, trade := range trades {
						traded += trade.Quantity().Units()
						if price := trade.Price().Units(); price != 100_000 && price != worse {
							t.Fatalf("trade price = %d", price)
						}
					}
					if traded != want.filled || taker.FilledUnits() != want.filled || taker.Status() != want.status {
						t.Fatalf("traded = %d, filled = %d, status = %d, want %+v", traded, taker.FilledUnits(), taker.Status(), want)
					}
					if _, rests := book.GetOrderSnapshot(taker.ID()); rests != want.rests {
						t.Fatalf("rests = %v, want %v", rests, want.rests)
					}
					if maker != nil {
						snapshot, resting := book.GetOrderSnapshot(maker.ID())
						left := maker.Quantity().Units() - want.filled
						if resting != (left > 0) || (resting && snapshot.RemainingQuantity != left) {
							t.Fatalf("maker resting = %v, snapshot = %+v, want remaining %d", resting, snapshot, left)
						}
					}
					if err := book.CheckInvariants(); err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

func scenarioOrder(
	t *testing.T,
	symbol domain.Symbol,
	account domain.AccountID,
	side domain.OrderSide,
	orderType domain.OrderType,
	tif domain.TimeInForce,
	postOnly bool,
) *domain.Order {
	t.Helper()
	spec := defaultOrderSpec(symbol)
	spec.id, spec.account, spec.side = 1<<40, account, side
	spec.orderType, spec.tif, spec.postOnly, spec.quantity = orderType, tif, postOnly, 500
	if orderType == domain.OrderTypeMarket {
		spec.price = 0
	}
	order, err := buildOrder(spec)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestScenarioInvalidCombinations(t *testing.T) {
	symbol, _, account, _ := newMatchingTestSetup(t)
	cases := []struct {
		name      string
		orderType domain.OrderType
		tif       domain.TimeInForce
		postOnly  bool
		want      error
	}{
		{"market GTC", domain.OrderTypeMarket, domain.TimeInForceGTC, false, domain.ErrMarketOrderRequiresIOC},
		{"market GTC post-only", domain.OrderTypeMarket, domain.TimeInForceGTC, true, domain.ErrPostOnlyRequiresLimit},
		{"market IOC post-only", domain.OrderTypeMarket, domain.TimeInForceIOC, true, domain.ErrPostOnlyRequiresLimit},
		{"market FOK post-only", domain.OrderTypeMarket, domain.TimeInForceFOK, true, domain.ErrPostOnlyRequiresLimit},
		{"limit IOC post-only", domain.OrderTypeLimit, domain.TimeInForceIOC, true, domain.ErrPostOnlyRequiresGTC},
		{"limit FOK post-only", domain.OrderTypeLimit, domain.TimeInForceFOK, true, domain.ErrPostOnlyRequiresGTC},
	}
	for _, tc := range cases {
		spec := defaultOrderSpec(symbol)
		spec.account, spec.orderType, spec.tif, spec.postOnly = account, tc.orderType, tc.tif, tc.postOnly
		if tc.orderType == domain.OrderTypeMarket {
			spec.price = 0
		}
		if _, err := buildOrder(spec); !errors.Is(err, tc.want) {
			t.Errorf("%s error = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestScenarioDuplicateOrderIDs(t *testing.T) {
	symbol, book, owner, other := newMatchingTestSetup(t)
	engine := newMatchingTestEngine(t, book)
	resting := newMatchingTestOrder(t, symbol, owner, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
	original := *resting
	processMatchingOrder(t, engine, resting)
	before := bookState(t, book)

	for _, side := range []domain.OrderSide{domain.OrderSideSell, domain.OrderSideBuy} {
		spec := defaultOrderSpec(symbol)
		spec.id, spec.account, spec.side = original.ID(), other, side
		duplicate, err := buildOrder(spec)
		if err != nil {
			t.Fatal(err)
		}
		trades, err := engine.Process(&duplicate, newMatchingTestExecution())
		if RejectCodeFor(err) != RejectDuplicateOrder || len(trades) != 0 || duplicate.Status() != domain.OrderStatusNew {
			t.Fatalf("side %d: trades = %d, error = %v", side, len(trades), err)
		}
	}
	if after := bookState(t, book); len(after[0]) != len(before[0]) || after[0][0] != before[0][0] {
		t.Fatalf("book changed: %+v", after)
	}

	if _, err := engine.Cancel(original.ID(), owner); err != nil {
		t.Fatal(err)
	}
	reused := original
	if _, err := engine.Process(&reused, newMatchingTestExecution()); err != nil {
		t.Fatalf("reuse after cancel: %v", err)
	}
}
