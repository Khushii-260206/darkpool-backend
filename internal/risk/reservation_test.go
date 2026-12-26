package risk

import (
	"errors"
	"math"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var testTime = time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

type fixture struct {
	symbol   domain.Symbol
	balances *account.Balances
	reserver *Reserver
	owner    domain.Account
}

func newFixture(t *testing.T, funds int64, maxFeeBPS uint32) fixture {
	t.Helper()
	btc, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	usd, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbol("BTC-USD", btc, usd, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := domain.NewAccountAt(1, testTime)
	if err != nil {
		t.Fatal(err)
	}
	balances := account.NewBalances()
	if funds > 0 {
		amount, err := domain.NewAmount(usd, funds)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := balances.Deposit(account.Transfer{ExternalRef: "dep", Account: owner, Amount: amount}); err != nil {
			t.Fatal(err)
		}
	}
	reserver, err := NewReserver(balances, maxFeeBPS)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{symbol, balances, reserver, owner}
}

func (f fixture) order(t *testing.T, id domain.OrderID, side domain.OrderSide, price, units int64) *domain.Order {
	t.Helper()
	quantity, err := domain.NewQuantity(f.symbol, units)
	if err != nil {
		t.Fatal(err)
	}
	orderType, tif := domain.OrderTypeMarket, domain.TimeInForceIOC
	var limit *domain.Price
	if price > 0 {
		value, err := domain.NewPrice(f.symbol, price)
		if err != nil {
			t.Fatal(err)
		}
		orderType, tif, limit = domain.OrderTypeLimit, domain.TimeInForceGTC, &value
	}
	order, err := domain.NewOrder(id, "client", f.owner.ID(), f.symbol, side, orderType, tif, limit, quantity, false, 1, testTime)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func (f fixture) assertFunds(t *testing.T, available, held int64) {
	t.Helper()
	balance, _ := f.balances.Balance(f.owner.ID(), f.symbol.QuoteAsset())
	if balance.Available().Units() != available || balance.Held().Units() != held {
		t.Fatalf("balance = %d/%d, want %d/%d",
			balance.Available().Units(), balance.Held().Units(), available, held)
	}
}

func TestReserveBuyHoldsNotionalPlusMaxFee(t *testing.T) {
	tests := []struct {
		name         string
		maxFeeBPS    uint32
		price, units int64
		held         int64
	}{
		{"no fee", 0, 100, 5, 500},
		{"exact fee", 100, 100, 5, 505},
		{"fee rounds up", 10, 100, 5, 501},
		{"one unit", 1, 1, 1, 2},
		{"full fee", 10_000, 100, 5, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, 10_000, tt.maxFeeBPS)
			reservation, err := f.reserver.ReserveBuy(f.owner, f.order(t, 7, domain.OrderSideBuy, tt.price, tt.units))
			if err != nil {
				t.Fatal(err)
			}
			if reservation.OrderID != 7 || reservation.AccountID != f.owner.ID() ||
				reservation.Amount.Units() != tt.held || reservation.Amount.Asset() != f.symbol.QuoteAsset() {
				t.Fatalf("reservation = %+v", reservation)
			}
			if stored, exists := f.reserver.Reservation(7); !exists || stored != reservation {
				t.Fatalf("Reservation() = %+v, %v", stored, exists)
			}
			f.assertFunds(t, 10_000-tt.held, tt.held)
		})
	}
}

func TestOverdraftIsRejectedBeforeTheBook(t *testing.T) {
	f := newFixture(t, 1_000, 100)
	book, err := orderbook.NewOrderBook(f.symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(order *domain.Order) error {
		if _, err := f.reserver.ReserveBuy(f.owner, order); err != nil {
			return err
		}
		_, err := engine.Process(order, matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime})
		return err
	}

	if err := submit(f.order(t, 1, domain.OrderSideBuy, 100, 6)); err != nil {
		t.Fatal(err)
	}
	err = submit(f.order(t, 2, domain.OrderSideBuy, 100, 4))
	if !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("error = %v", err)
	}
	if code := matching.RejectCodeFor(err); code != matching.RejectInsufficientFunds {
		t.Errorf("reject code = %q", code)
	}
	if _, exists := book.GetOrderSnapshot(2); exists {
		t.Error("rejected order reached the book")
	}
	if _, exists := f.reserver.Reservation(2); exists {
		t.Error("rejected order has a reservation")
	}
	f.assertFunds(t, 394, 606)
}

func TestReserveBuyRejections(t *testing.T) {
	f := newFixture(t, 1_000, 0)
	buy := func() *domain.Order { return f.order(t, 2, domain.OrderSideBuy, 1, 1) }
	if _, err := f.reserver.ReserveBuy(f.owner, f.order(t, 1, domain.OrderSideBuy, 1, 100)); err != nil {
		t.Fatal(err)
	}
	other, err := domain.NewAccountAt(2, testTime)
	if err != nil {
		t.Fatal(err)
	}
	suspended := f.owner
	if err := suspended.Suspend(); err != nil {
		t.Fatal(err)
	}
	opened := buy()
	if err := opened.Open(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		owner domain.Account
		order *domain.Order
		err   error
	}{
		{"nil order", f.owner, nil, ErrNilOrder},
		{"no account", domain.Account{}, buy(), ErrInvalidAccount},
		{"other account", other, buy(), ErrAccountMismatch},
		{"suspended", suspended, buy(), ErrAccountNotActive},
		{"not new", f.owner, opened, ErrNotNewOrder},
		{"reserved twice", f.owner, f.order(t, 1, domain.OrderSideBuy, 1, 1), ErrAlreadyReserved},
		{"sell", f.owner, f.order(t, 2, domain.OrderSideSell, 1, 1), ErrNotBuyOrder},
		{"market buy", f.owner, f.order(t, 2, domain.OrderSideBuy, 0, 1), domain.ErrMaxPriceRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := f.reserver.ReserveBuy(tt.owner, tt.order); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}
	f.assertFunds(t, 900, 100)
}

func TestReserveBuyWithNoFunds(t *testing.T) {
	f := newFixture(t, 0, 0)
	_, err := f.reserver.ReserveBuy(f.owner, f.order(t, 1, domain.OrderSideBuy, 1, 1))
	if !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("error = %v", err)
	}
}

func TestReservationOverflow(t *testing.T) {
	f := newFixture(t, 1_000, 1)
	_, err := f.reserver.ReserveBuy(f.owner, f.order(t, 1, domain.OrderSideBuy, math.MaxInt64, 1))
	if !errors.Is(err, ErrReservationOverflow) {
		t.Fatalf("error = %v", err)
	}
	f.assertFunds(t, 1_000, 0)
}

func TestNewReserverAndNilReceiver(t *testing.T) {
	if _, err := NewReserver(nil, 0); !errors.Is(err, ErrNilBalances) {
		t.Errorf("nil balances error = %v", err)
	}
	if _, err := NewReserver(account.NewBalances(), 10_001); !errors.Is(err, ErrInvalidMaxFee) {
		t.Errorf("max fee error = %v", err)
	}
	var missing *Reserver
	if _, err := missing.ReserveBuy(domain.Account{}, nil); !errors.Is(err, ErrNilReserver) {
		t.Errorf("nil ReserveBuy() error = %v", err)
	}
	if _, exists := missing.Reservation(1); exists {
		t.Error("nil Reservation() found one")
	}
}
