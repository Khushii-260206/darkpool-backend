package risk

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type market struct {
	fixture
	seller   fixture
	engine   *matching.Engine
	sequence int64
	trades   int64
	takerBPS int64
	makerBPS int64
}

func newMarket(t *testing.T, funds int64, maxFeeBPS uint32) *market {
	t.Helper()
	f := newFixture(t, funds, maxFeeBPS)
	return &market{fixture: f, seller: f.otherTrader(t, 2, 0, 1_000), engine: newEngine(t, f)}
}

func (m *market) submit(t *testing.T, owner fixture, order *domain.Order) []domain.Trade {
	t.Helper()
	reserve := m.reserver.ReserveBuy
	if order.Side() == domain.OrderSideSell {
		reserve = m.reserver.ReserveSell
	}
	if _, err := reserve(owner.owner, order); err != nil {
		t.Fatal(err)
	}
	m.sequence++
	trades, err := m.engine.Process(order, matching.ExecutionMetadata{
		FirstTradeID: domain.TradeID(m.trades + 1), Sequence: m.sequence, ExecutedAt: testTime,
		TakerFeeBPS: m.takerBPS, MakerFeeBPS: m.makerBPS,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.trades += int64(len(trades))
	return trades
}

func (m *market) apply(t *testing.T, trades []domain.Trade) (paid, refunded int64) {
	t.Helper()
	for _, trade := range trades {
		settlement, err := m.reserver.ApplyTrade(trade)
		if err != nil {
			t.Fatal(err)
		}
		paid += settlement.Buyer.Amount.Units()
		refunded += settlement.Buyer.Released.Units()
	}
	return paid, refunded
}

func (m *market) cappedBuy(t *testing.T, id domain.OrderID, maxPrice, units int64) *domain.Order {
	t.Helper()
	price, err := domain.NewPrice(m.symbol, maxPrice)
	if err != nil {
		t.Fatal(err)
	}
	order, err := m.order(t, id, domain.OrderSideBuy, 0, units).WithMaxPrice(price)
	if err != nil {
		t.Fatal(err)
	}
	return &order
}

func TestOverdraftBoundaryIsExact(t *testing.T) {
	tests := []struct {
		name     string
		required int64
		order    func(t *testing.T, m *market) *domain.Order
	}{
		{"limit buy", 707, func(t *testing.T, m *market) *domain.Order {
			return m.order(t, 1, domain.OrderSideBuy, 100, 7)
		}},
		{"fee rounded up", 307, func(t *testing.T, m *market) *domain.Order {
			return m.order(t, 1, domain.OrderSideBuy, 101, 3)
		}},
		{"market buy", 707, func(t *testing.T, m *market) *domain.Order {
			return m.cappedBuy(t, 1, 100, 7)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			short := newMarket(t, tt.required-1, 100)
			if _, err := short.reserver.ReserveBuy(short.owner, tt.order(t, short)); !errors.Is(err, domain.ErrInsufficientAvailable) {
				t.Fatalf("one unit short error = %v", err)
			}
			short.assertFunds(t, tt.required-1, 0)

			exact := newMarket(t, tt.required, 100)
			if _, err := exact.reserver.ReserveBuy(exact.owner, tt.order(t, exact)); err != nil {
				t.Fatal(err)
			}
			exact.assertFunds(t, 0, tt.required)
		})
	}
}

func TestSellOverdraftBoundaryIsExact(t *testing.T) {
	f := newFixture(t, 0, 0)
	f.depositBase(t, 5)
	if _, err := f.reserver.ReserveSell(f.owner, f.order(t, 1, domain.OrderSideSell, 100, 6)); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("one unit over error = %v", err)
	}
	f.assertBase(t, 5, 0)
	if _, err := f.reserver.ReserveSell(f.owner, f.order(t, 1, domain.OrderSideSell, 100, 5)); err != nil {
		t.Fatal(err)
	}
	f.assertBase(t, 0, 5)
}

func TestHeldFundsCannotBeSpentAgain(t *testing.T) {
	f := newFixture(t, 1_000, 0)
	first := f.order(t, 1, domain.OrderSideBuy, 100, 8)
	if _, err := f.reserver.ReserveBuy(f.owner, first); err != nil {
		t.Fatal(err)
	}
	second := f.order(t, 2, domain.OrderSideBuy, 100, 3)
	if _, err := f.reserver.ReserveBuy(f.owner, second); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("second order error = %v", err)
	}
	amount, err := domain.NewAmount(f.symbol.QuoteAsset(), 201)
	if err != nil {
		t.Fatal(err)
	}
	withdrawal := account.Transfer{ExternalRef: "wd", Account: f.owner, Amount: amount}
	if _, err := f.balances.Withdraw(withdrawal); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("withdrawal error = %v", err)
	}

	if err := first.Reject(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserver.Release(orderbook.SnapshotOf(*first)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserver.ReserveBuy(f.owner, second); err != nil {
		t.Fatal(err)
	}
	f.assertFunds(t, 700, 300)
}

func TestSmallestOrderStillReservesAFee(t *testing.T) {
	tests := []struct {
		maxFeeBPS uint32
		held      int64
	}{{0, 1}, {1, 2}, {10_000, 2}}
	for _, tt := range tests {
		f := newFixture(t, 10, tt.maxFeeBPS)
		if _, err := f.reserver.ReserveBuy(f.owner, f.order(t, 1, domain.OrderSideBuy, 1, 1)); err != nil {
			t.Fatal(err)
		}
		f.assertFunds(t, 10-tt.held, tt.held)
	}
}

func TestFeeBelowOneUnitIsNotCharged(t *testing.T) {
	m := newMarket(t, 1_000, 100)
	m.takerBPS, m.makerBPS = 100, 100
	m.submit(t, m.seller, m.seller.order(t, 1, domain.OrderSideSell, 99, 1))
	trades := m.submit(t, m.fixture, m.order(t, 2, domain.OrderSideBuy, 99, 1))

	paid, refunded := m.apply(t, trades)
	if trades[0].TakerFee() != 0 || trades[0].MakerFee() != 0 || paid != 99 || refunded != 1 {
		t.Fatalf("fees %d/%d, paid %d, refunded %d", trades[0].TakerFee(), trades[0].MakerFee(), paid, refunded)
	}
	m.assertFunds(t, 1_000-100+1, 99)
}

func TestManySmallFillsNeverOutrunTheReservation(t *testing.T) {
	m := newMarket(t, 2_000, 100)
	m.makerBPS = 100
	m.submit(t, m.fixture, m.order(t, 1, domain.OrderSideBuy, 101, 10))
	m.assertFunds(t, 2_000-1_021, 1_021)

	var paid, refunded int64
	for i := range domain.OrderID(10) {
		trades := m.submit(t, m.seller, m.seller.order(t, i+2, domain.OrderSideSell, 101, 1))
		fillPaid, fillRefunded := m.apply(t, trades)
		paid, refunded = paid+fillPaid, refunded+fillRefunded
	}

	if paid != 1_020 || refunded != 1 {
		t.Fatalf("paid %d, refunded %d", paid, refunded)
	}
	if _, held := m.reserver.Reservation(1); held {
		t.Error("filled order is still reserved")
	}
	m.assertFunds(t, 2_000-1_021+1, 1_020)
}

func TestBuyerPaysTheRateForItsRole(t *testing.T) {
	for name, buyerFirst := range map[string]bool{"buyer is maker": true, "buyer is taker": false} {
		t.Run(name, func(t *testing.T) {
			m := newMarket(t, 10_000, 100)
			m.takerBPS, m.makerBPS = 80, 20
			buy := m.order(t, 1, domain.OrderSideBuy, 1_000, 5)
			sell := m.seller.order(t, 2, domain.OrderSideSell, 1_000, 5)
			want := int64(5_000 + 40)
			var trades []domain.Trade
			if buyerFirst {
				want = 5_000 + 10
				m.submit(t, m.fixture, buy)
				trades = m.submit(t, m.seller, sell)
			} else {
				m.submit(t, m.seller, sell)
				trades = m.submit(t, m.fixture, buy)
			}
			paid, refunded := m.apply(t, trades)
			if paid != want || refunded != 5_050-want {
				t.Fatalf("paid %d, refunded %d, want %d and %d", paid, refunded, want, 5_050-want)
			}
		})
	}
}

func TestPriceImprovementRefunds(t *testing.T) {
	type ask struct{ price, units int64 }
	tests := []struct {
		name     string
		asks     []ask
		takerBPS int64
		maxFee   uint32
		paid     int64
		refunded int64
	}{
		{"several price levels", []ask{{90, 2}, {95, 3}, {100, 5}}, 0, 0, 965, 35},
		{"cheaper price lowers the fee too", []ask{{90, 10}}, 100, 100, 909, 101},
		{"no improvement", []ask{{100, 10}}, 100, 100, 1_010, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMarket(t, 2_000, tt.maxFee)
			m.takerBPS = tt.takerBPS
			for i, a := range tt.asks {
				m.submit(t, m.seller, m.seller.order(t, domain.OrderID(i+1), domain.OrderSideSell, a.price, a.units))
			}
			trades := m.submit(t, m.fixture, m.order(t, 9, domain.OrderSideBuy, 100, 10))
			paid, refunded := m.apply(t, trades)
			if paid != tt.paid || refunded != tt.refunded {
				t.Fatalf("paid %d, refunded %d, want %d and %d", paid, refunded, tt.paid, tt.refunded)
			}
			m.assertFunds(t, 2_000-paid, paid)
		})
	}
}

func TestPartialMarketBuyReturnsEverythingUnspent(t *testing.T) {
	m := newMarket(t, 1_000, 0)
	m.submit(t, m.seller, m.seller.order(t, 1, domain.OrderSideSell, 100, 4))
	order := m.cappedBuy(t, 2, 120, 6)
	paid, refunded := m.apply(t, m.submit(t, m.fixture, order))
	if paid != 400 || refunded != 80 {
		t.Fatalf("paid %d, refunded %d", paid, refunded)
	}
	m.assertFunds(t, 360, 640)

	released, err := m.reserver.Release(orderbook.SnapshotOf(*order))
	if err != nil || released.Amount.Units() != 240 {
		t.Fatalf("Release() = %+v, %v", released, err)
	}
	m.assertFunds(t, 600, 400)
}
