package matching

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type rejectFixture struct {
	symbol domain.Symbol
	other  domain.Symbol
	banded domain.Symbol
	halted domain.Symbol
}

type orderSpec struct {
	id            domain.OrderID
	clientOrderID string
	account       domain.AccountID
	symbol        domain.Symbol
	side          domain.OrderSide
	orderType     domain.OrderType
	tif           domain.TimeInForce
	price         int64
	quantity      int64
	postOnly      bool
}

func newRejectSymbol(t *testing.T, baseCode string, bps uint32, status domain.SymbolStatus) domain.Symbol {
	t.Helper()
	base, err := domain.NewAsset(baseCode, baseCode, 5)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbolWithConfig(baseCode+"-USDT", base, quote, 1000, 100, domain.SymbolConfig{
		MinQuantity:  200,
		MaxQuantity:  10_000,
		PriceBandBPS: bps,
		Status:       status,
	})
	if err != nil {
		t.Fatal(err)
	}
	return symbol
}

func defaultOrderSpec(symbol domain.Symbol) orderSpec {
	return orderSpec{
		id:            2,
		clientOrderID: "client-2",
		account:       2,
		symbol:        symbol,
		side:          domain.OrderSideBuy,
		orderType:     domain.OrderTypeLimit,
		tif:           domain.TimeInForceGTC,
		price:         100_000,
		quantity:      1000,
	}
}

func buildOrder(spec orderSpec) (domain.Order, error) {
	quantity, err := domain.NewQuantity(spec.symbol, spec.quantity)
	if err != nil {
		return domain.Order{}, err
	}
	var price *domain.Price
	if spec.price != 0 {
		value, err := domain.NewPrice(spec.symbol, spec.price)
		if err != nil {
			return domain.Order{}, err
		}
		price = &value
	}
	return domain.NewOrder(spec.id, spec.clientOrderID, spec.account, spec.symbol, spec.side, spec.orderType, spec.tif, price, quantity, spec.postOnly, 1, matchingTestTime)
}

func submit(t *testing.T, bookSymbol domain.Symbol, spec orderSpec, reference int64) error {
	t.Helper()
	book, err := orderbook.NewOrderBook(bookSymbol)
	if err != nil {
		t.Fatal(err)
	}
	maker := defaultOrderSpec(bookSymbol)
	maker.id, maker.account, maker.side = 1, 1, domain.OrderSideSell
	if bookSymbol.IsTrading() {
		resting, err := buildOrder(maker)
		if err != nil {
			t.Fatal(err)
		}
		addRestingOrder(t, book, &resting)
	}
	order, err := buildOrder(spec)
	if err != nil {
		return err
	}
	execution := newMatchingTestExecution()
	if reference != 0 {
		price, err := domain.NewPrice(bookSymbol, reference)
		if err != nil {
			t.Fatal(err)
		}
		execution.ReferencePrice = &price
	}
	_, err = newMatchingTestEngine(t, book).Process(&order, execution)
	return err
}

func TestEveryRejectCode(t *testing.T) {
	fixture := rejectFixture{
		symbol: newRejectSymbol(t, "BTC", 0, domain.SymbolStatusTrading),
		other:  newRejectSymbol(t, "ETH", 0, domain.SymbolStatusTrading),
		banded: newRejectSymbol(t, "SOL", 500, domain.SymbolStatusTrading),
		halted: newRejectSymbol(t, "BTC", 0, domain.SymbolStatusHalted),
	}

	cases := []struct {
		want   RejectCode
		reject func(t *testing.T, spec orderSpec) error
	}{
		{RejectInvalidOrderID, edited(fixture, func(s *orderSpec) { s.id = 0 })},
		{RejectInvalidAccount, edited(fixture, func(s *orderSpec) { s.account = 0 })},
		{RejectInvalidClientOrderID, edited(fixture, func(s *orderSpec) { s.clientOrderID = " " })},
		{RejectClientOrderIDTooLong, edited(fixture, func(s *orderSpec) {
			s.clientOrderID = strings.Repeat("a", domain.MaxClientOrderIDLength+1)
		})},
		{RejectDuplicateOrder, edited(fixture, func(s *orderSpec) { s.id = 1 })},
		{RejectInvalidOrderStatus, func(t *testing.T, spec orderSpec) error {
			book, err := orderbook.NewOrderBook(fixture.symbol)
			if err != nil {
				t.Fatal(err)
			}
			order, err := buildOrder(spec)
			if err != nil {
				t.Fatal(err)
			}
			engine := newMatchingTestEngine(t, book)
			processMatchingOrder(t, engine, &order)
			_, err = engine.Process(&order, newMatchingTestExecution())
			return err
		}},
		{RejectInvalidSymbol, func(_ *testing.T, _ orderSpec) error {
			_, err := domain.NewPrice(domain.Symbol{}, 1000)
			return err
		}},
		{RejectSymbolMismatch, edited(fixture, func(s *orderSpec) { s.symbol = fixture.other })},
		{RejectSymbolNotTrading, func(t *testing.T, spec orderSpec) error {
			spec.symbol = fixture.halted
			return submit(t, fixture.halted, spec, 0)
		}},
		{RejectInvalidSide, edited(fixture, func(s *orderSpec) { s.side = 0 })},
		{RejectInvalidOrderType, edited(fixture, func(s *orderSpec) { s.orderType = 0 })},
		{RejectInvalidTimeInForce, edited(fixture, func(s *orderSpec) { s.tif = 0 })},
		{RejectMarketRequiresIOCOrFOK, edited(fixture, func(s *orderSpec) {
			s.orderType, s.price = domain.OrderTypeMarket, 0
		})},
		{RejectPostOnlyRequiresLimit, edited(fixture, func(s *orderSpec) {
			s.orderType, s.price, s.tif, s.postOnly = domain.OrderTypeMarket, 0, domain.TimeInForceIOC, true
		})},
		{RejectPostOnlyRequiresGTC, edited(fixture, func(s *orderSpec) {
			s.tif, s.postOnly = domain.TimeInForceIOC, true
		})},
		{RejectPostOnlyWouldTrade, edited(fixture, func(s *orderSpec) { s.postOnly = true })},
		{RejectPriceRequired, edited(fixture, func(s *orderSpec) { s.price = 0 })},
		{RejectPriceNotAllowed, edited(fixture, func(s *orderSpec) {
			s.orderType, s.tif = domain.OrderTypeMarket, domain.TimeInForceIOC
		})},
		{RejectInvalidPrice, edited(fixture, func(s *orderSpec) { s.price = -1000 })},
		{RejectPriceNotOnTick, edited(fixture, func(s *orderSpec) { s.price = 100_001 })},
		{RejectPriceOutsideBand, func(t *testing.T, spec orderSpec) error {
			spec.symbol, spec.price = fixture.banded, 200_000
			return submit(t, fixture.banded, spec, 100_000)
		}},
		{RejectPriceBandReferenceMissing, func(t *testing.T, spec orderSpec) error {
			spec.symbol = fixture.banded
			return submit(t, fixture.banded, spec, 0)
		}},
		{RejectInvalidQuantity, edited(fixture, func(s *orderSpec) { s.quantity = 0 })},
		{RejectQuantityNotOnLot, edited(fixture, func(s *orderSpec) { s.quantity = 250 })},
		{RejectQuantityBelowMinimum, edited(fixture, func(s *orderSpec) { s.quantity = 100 })},
		{RejectQuantityAboveMaximum, edited(fixture, func(s *orderSpec) { s.quantity = 10_100 })},
		{RejectInsufficientFunds, func(_ *testing.T, _ orderSpec) error {
			return fmt.Errorf("reserve funds: %w", domain.ErrInsufficientAvailable)
		}},
		{RejectAccountNotActive, func(_ *testing.T, _ orderSpec) error {
			return domain.ErrAccountNotActive
		}},
		{RejectInsufficientLiquidity, edited(fixture, func(s *orderSpec) {
			s.tif, s.quantity = domain.TimeInForceFOK, 2000
		})},
		{RejectSelfTrade, edited(fixture, func(s *orderSpec) { s.account = 1 })},
		{RejectEngineUnavailable, func(_ *testing.T, _ orderSpec) error { return ErrWorkerClosed }},
		{RejectRequestCanceled, func(_ *testing.T, _ orderSpec) error { return context.Canceled }},
		{RejectOrderNotFound, func(t *testing.T, _ orderSpec) error {
			_, book, account, _ := newMatchingTestSetup(t)
			_, err := newMatchingTestEngine(t, book).Cancel(1, account)
			return err
		}},
		{RejectInvalidSymbol, func(t *testing.T, _ orderSpec) error {
			_, book, _, _ := newMatchingTestSetup(t)
			return newMatchingTestEngine(t, book).SetStatus(0)
		}},
		{RejectInvalidAmend, func(t *testing.T, _ orderSpec) error {
			symbol, book, account, _ := newMatchingTestSetup(t)
			maker := newMatchingTestOrder(t, symbol, account, domain.OrderSideSell, domain.OrderTypeLimit, 100_000, 500)
			addRestingOrder(t, book, maker)
			engine := newMatchingTestEngine(t, book)
			processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, account+1, domain.OrderSideBuy, domain.OrderTypeLimit, 100_000, 300))
			price, _ := maker.Price()
			quantity, err := domain.NewQuantity(symbol, 300)
			if err != nil {
				t.Fatal(err)
			}
			_, err = engine.Amend(Amendment{OrderID: maker.ID(), AccountID: account, Price: price, Quantity: quantity}, newMatchingTestExecution())
			return err
		}},
		{RejectNotionalTooLarge, func(_ *testing.T, _ orderSpec) error { return domain.ErrNotionalOverflow }},
		{RejectInternalError, func(_ *testing.T, _ orderSpec) error { return ErrTradeIDOverflow }},
	}

	covered := make(map[RejectCode]bool)
	for _, tc := range cases {
		t.Run(string(tc.want), func(t *testing.T) {
			err := tc.reject(t, defaultOrderSpec(fixture.symbol))
			if got := RejectCodeFor(err); got != tc.want {
				t.Fatalf("RejectCodeFor(%v) = %q, want %q", err, got, tc.want)
			}
		})
		covered[tc.want] = true
	}
	for _, rule := range rejectRules {
		if !covered[rule.code] {
			t.Errorf("no test for reject code %q", rule.code)
		}
	}
}

func edited(fixture rejectFixture, change func(*orderSpec)) func(*testing.T, orderSpec) error {
	return func(t *testing.T, spec orderSpec) error {
		change(&spec)
		return submit(t, fixture.symbol, spec, 0)
	}
}

func TestRejectCodeForWrappedAndUnknownErrors(t *testing.T) {
	cases := []struct {
		err  error
		want RejectCode
	}{
		{nil, RejectNone},
		{errors.New("boom"), RejectInternalError},
		{fmt.Errorf("validate incoming order: %w", orderbook.ErrDuplicateOrder), RejectDuplicateOrder},
		{ErrEngineUnavailable, RejectEngineUnavailable},
		{context.DeadlineExceeded, RejectRequestCanceled},
	}
	for _, tc := range cases {
		if got := RejectCodeFor(tc.err); got != tc.want {
			t.Errorf("RejectCodeFor(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
