package risk

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func TestMarketBuyNeverCostsMoreThanItsReservation(t *testing.T) {
	tests := []struct {
		name   string
		tif    domain.TimeInForce
		units  int64
		filled int64
		spent  int64
		err    error
	}{
		{"fills within cap", domain.TimeInForceIOC, 4, 4, 410, nil},
		{"stops at cap", domain.TimeInForceIOC, 9, 6, 630, nil},
		{"fill or kill within cap", domain.TimeInForceFOK, 6, 6, 630, nil},
		{"fill or kill beyond cap", domain.TimeInForceFOK, 7, 0, 0, matching.ErrInsufficientLiquidity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, 10_000, 0)
			book, err := orderbook.NewOrderBook(f.symbol)
			if err != nil {
				t.Fatal(err)
			}
			engine, err := matching.NewEngine(book)
			if err != nil {
				t.Fatal(err)
			}
			maker := f
			if maker.owner, err = domain.NewAccountAt(2, testTime); err != nil {
				t.Fatal(err)
			}
			execution := matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime}
			for i, price := range []int64{100, 110, 200} {
				ask := maker.order(t, domain.OrderID(i+1), domain.OrderSideSell, price, 3)
				if _, err := engine.Process(ask, execution); err != nil {
					t.Fatal(err)
				}
			}

			quantity, err := domain.NewQuantity(f.symbol, tt.units)
			if err != nil {
				t.Fatal(err)
			}
			market, err := domain.NewOrder(9, "market", f.owner.ID(), f.symbol, domain.OrderSideBuy,
				domain.OrderTypeMarket, tt.tif, nil, quantity, false, 1, testTime)
			if err != nil {
				t.Fatal(err)
			}
			maxPrice, err := domain.NewPrice(f.symbol, 110)
			if err != nil {
				t.Fatal(err)
			}
			order, err := market.WithMaxPrice(maxPrice)
			if err != nil {
				t.Fatal(err)
			}

			reservation, err := f.reserver.ReserveBuy(f.owner, &order)
			if err != nil {
				t.Fatal(err)
			}
			if reservation.Amount.Units() != 110*tt.units {
				t.Fatalf("reserved %d, want %d", reservation.Amount.Units(), 110*tt.units)
			}
			trades, err := engine.Process(&order, execution)
			if matching.RejectCodeFor(err) != matching.RejectCodeFor(tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			var filled, spent int64
			for _, trade := range trades {
				filled += trade.Quantity().Units()
				spent += trade.Quantity().Units() * trade.Price().Units()
			}
			if filled != tt.filled || spent != tt.spent || spent > reservation.Amount.Units() {
				t.Fatalf("filled %d for %d, want %d for %d", filled, spent, tt.filled, tt.spent)
			}
			if _, resting := book.GetOrderSnapshot(9); resting {
				t.Error("market order is resting")
			}
		})
	}
}
