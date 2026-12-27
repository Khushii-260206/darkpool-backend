package ledger

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func newSettlementTrade(t *testing.T, takerSide domain.OrderSide, takerFee, makerFee int64) domain.Trade {
	t.Helper()
	btc, usd := newAsset(t, "BTC"), newAsset(t, "USD")
	symbol, err := domain.NewSymbol("BTC-USD", btc, usd, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewPrice(symbol, 5_000)
	if err != nil {
		t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(symbol, 200)
	if err != nil {
		t.Fatal(err)
	}
	trade, err := domain.NewTrade(9, symbol, 1, 11, 2, 22, takerSide, price, quantity, takerFee, makerFee, 4, 0, testTime)
	if err != nil {
		t.Fatal(err)
	}
	return trade
}

func newFeeAccount(t *testing.T, id domain.AccountID, accountType domain.AccountType) domain.Account {
	t.Helper()
	account, err := domain.NewAccountWithTypeAt(id, accountType, testTime)
	if err != nil {
		t.Fatal(err)
	}
	return account
}

func TestSettleTrade(t *testing.T) {
	type line struct {
		account   domain.AccountID
		asset     string
		entryType EntryType
		delta     int64
	}
	tests := []struct {
		name               string
		side               domain.OrderSide
		takerFee, makerFee int64
		want               []line
	}{
		{"taker buys", domain.OrderSideBuy, 30, 10, []line{
			{22, "USD", EntryPrincipal, -10_000}, {11, "USD", EntryPrincipal, 10_000},
			{11, "BTC", EntryPrincipal, -200}, {22, "BTC", EntryPrincipal, 200},
			{22, "USD", EntryFee, -30}, {11, "USD", EntryFee, -10}, {99, "USD", EntryFee, 40},
		}},
		{"taker sells", domain.OrderSideSell, 30, 10, []line{
			{11, "USD", EntryPrincipal, -10_000}, {22, "USD", EntryPrincipal, 10_000},
			{22, "BTC", EntryPrincipal, -200}, {11, "BTC", EntryPrincipal, 200},
			{11, "USD", EntryFee, -10}, {22, "USD", EntryFee, -30}, {99, "USD", EntryFee, 40},
		}},
		{"no fees", domain.OrderSideBuy, 0, 0, []line{
			{22, "USD", EntryPrincipal, -10_000}, {11, "USD", EntryPrincipal, 10_000},
			{11, "BTC", EntryPrincipal, -200}, {22, "BTC", EntryPrincipal, 200},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trade := newSettlementTrade(t, tt.side, tt.takerFee, tt.makerFee)
			transaction, err := SettleTrade(trade, newFeeAccount(t, 99, domain.AccountTypeFee))
			if err != nil {
				t.Fatal(err)
			}
			if id, ok := transaction.TradeID(); !ok || id != 9 || transaction.Sequence() != 4 ||
				!transaction.Time().Equal(testTime) {
				t.Errorf("transaction = %+v", transaction)
			}
			entries := transaction.Entries()
			if len(entries) != len(tt.want) {
				t.Fatalf("Entries() = %+v", entries)
			}
			for i, entry := range entries {
				got := line{entry.AccountID(), entry.Asset().Code(), entry.Type(), entry.Delta()}
				if got != tt.want[i] {
					t.Errorf("entry %d = %+v, want %+v", i, got, tt.want[i])
				}
			}
		})
	}
}

func TestSettleTradeRejections(t *testing.T) {
	fees := newFeeAccount(t, 99, domain.AccountTypeFee)
	trade := newSettlementTrade(t, domain.OrderSideBuy, 1, 1)
	for name, account := range map[string]domain.Account{
		"missing": {},
		"user":    newFeeAccount(t, 99, domain.AccountTypeUser),
		"buyer":   newFeeAccount(t, 22, domain.AccountTypeFee),
		"seller":  newFeeAccount(t, 11, domain.AccountTypeFee),
	} {
		if _, err := SettleTrade(trade, account); !errors.Is(err, ErrInvalidFeeAccount) {
			t.Errorf("%s account error = %v", name, err)
		}
	}
	excessive := newSettlementTrade(t, domain.OrderSideBuy, 10_001, 0)
	if _, err := SettleTrade(excessive, fees); !errors.Is(err, ErrInvalidTradeFees) {
		t.Errorf("fee error = %v", err)
	}
	if _, err := SettleTrade(domain.Trade{}, fees); err == nil {
		t.Error("zero trade settled")
	}
}
