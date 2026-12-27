package risk

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

func TestBuyerFeeMustFitTheReservation(t *testing.T) {
	tests := []struct {
		name string
		rate int64
		err  error
	}{
		{"at the reserved rate", 100, nil},
		{"above the reserved rate", 200, ErrFillExceedsReserved},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, 10_000, 100)
			seller := f.otherTrader(t, 2, 0, 10)
			engine := newEngine(t, f)
			execution := matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime, TakerFeeBPS: tt.rate}

			ask := seller.order(t, 1, domain.OrderSideSell, 100, 5)
			if _, err := f.reserver.ReserveSell(seller.owner, ask); err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Process(ask, execution); err != nil {
				t.Fatal(err)
			}
			bid := f.order(t, 2, domain.OrderSideBuy, 100, 5)
			if _, err := f.reserver.ReserveBuy(f.owner, bid); err != nil {
				t.Fatal(err)
			}
			trades, err := engine.Process(bid, execution)
			if err != nil || len(trades) != 1 {
				t.Fatalf("Process() = %v, %v", trades, err)
			}
			if _, err := f.reserver.ApplyTrade(trades[0]); !errors.Is(err, tt.err) {
				t.Fatalf("ApplyTrade() error = %v, want %v", err, tt.err)
			}
		})
	}
}
