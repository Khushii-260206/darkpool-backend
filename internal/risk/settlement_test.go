package risk

import (
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/ledger"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

func TestHeldFundsMatchLedgerDebits(t *testing.T) {
	f := newFixture(t, 100_000, 100)
	seller := f.otherTrader(t, 2, 0, 100)
	engine := newEngine(t, f)
	execution := matching.ExecutionMetadata{
		FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime, TakerFeeBPS: 75, MakerFeeBPS: 25,
	}
	feeAccount, err := domain.NewAccountWithTypeAt(9, domain.AccountTypeFee, testTime)
	if err != nil {
		t.Fatal(err)
	}

	ask := seller.order(t, 1, domain.OrderSideSell, 900, 7)
	if _, err := f.reserver.ReserveSell(seller.owner, ask); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Process(ask, execution); err != nil {
		t.Fatal(err)
	}
	bid := f.order(t, 2, domain.OrderSideBuy, 1_000, 7)
	if _, err := f.reserver.ReserveBuy(f.owner, bid); err != nil {
		t.Fatal(err)
	}
	trades, err := engine.Process(bid, execution)
	if err != nil || len(trades) != 1 {
		t.Fatalf("Process() = %v, %v", trades, err)
	}

	held, err := f.reserver.ApplyTrade(trades[0])
	if err != nil {
		t.Fatal(err)
	}
	transaction, err := ledger.SettleTrade(trades[0], feeAccount)
	if err != nil {
		t.Fatal(err)
	}
	debits := map[domain.AccountID]map[domain.Asset]int64{f.owner.ID(): {}, seller.owner.ID(): {}}
	for _, entry := range transaction.Entries() {
		if _, trader := debits[entry.AccountID()]; trader {
			debits[entry.AccountID()][entry.Asset()] += entry.Delta()
		}
	}
	if got := -debits[f.owner.ID()][f.symbol.QuoteAsset()]; got != held.Buyer.Amount.Units() {
		t.Errorf("buyer debit = %d, held = %d", got, held.Buyer.Amount.Units())
	}
	if got := -debits[seller.owner.ID()][f.symbol.BaseAsset()]; got != held.Seller.Amount.Units() {
		t.Errorf("seller debit = %d, held = %d", got, held.Seller.Amount.Units())
	}
}
