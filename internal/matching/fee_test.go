package matching

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestFeesAreChargedPerTradeAndRoundedDown(t *testing.T) {
	symbol, _, engine := extremeSetup(t, 0)
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, 1, domain.OrderSideSell, domain.OrderTypeLimit, 100, 3))
	processMatchingOrder(t, engine, newMatchingTestOrder(t, symbol, 2, domain.OrderSideSell, domain.OrderTypeLimit, 101, 7))
	execution := newMatchingTestExecution()
	execution.TakerFeeBPS, execution.MakerFeeBPS = 100, 50

	taker := newMatchingTestOrder(t, symbol, 3, domain.OrderSideBuy, domain.OrderTypeLimit, 101, 10)
	trades, err := engine.Process(taker, execution)
	if err != nil || len(trades) != 2 {
		t.Fatalf("Process() = %v, %v", trades, err)
	}
	for _, trade := range trades {
		notional, err := domain.QuoteNotional(trade.Price(), trade.Quantity())
		if err != nil {
			t.Fatal(err)
		}
		wantTaker, wantMaker := notional.Units()*100/10_000, notional.Units()*50/10_000
		if trade.TakerFee() != wantTaker || trade.MakerFee() != wantMaker {
			t.Errorf("trade %d fees = %d/%d, want %d/%d",
				trade.ID(), trade.TakerFee(), trade.MakerFee(), wantTaker, wantMaker)
		}
	}
}
