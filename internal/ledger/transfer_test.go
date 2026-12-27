package ledger

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func newTransferRequest(t *testing.T, ref string, owner domain.Account, asset domain.Asset, units int64) account.Transfer {
	t.Helper()
	amount, err := domain.NewAmount(asset, units)
	if err != nil {
		t.Fatal(err)
	}
	return account.Transfer{ExternalRef: ref, Account: owner, Amount: amount}
}

func TestPostDepositAndWithdrawal(t *testing.T) {
	usd := newAsset(t, "USD")
	user := newFeeAccount(t, 1, domain.AccountTypeUser)
	world := newFeeAccount(t, 9, domain.AccountTypeWorld)
	posts := []struct {
		kind  TransactionKind
		post  func(account.Transfer, domain.Account, int64, time.Time) (Transaction, error)
		delta int64
	}{
		{TransactionDeposit, PostDeposit, 50},
		{TransactionWithdrawal, PostWithdrawal, -50},
	}
	for _, tt := range posts {
		transaction, err := tt.post(newTransferRequest(t, "ref", user, usd, 50), world, 3, testTime)
		if err != nil {
			t.Fatal(err)
		}
		if ref, ok := transaction.ExternalRef(); !ok || ref != "ref" || transaction.Kind() != tt.kind ||
			transaction.Sequence() != 3 {
			t.Errorf("transaction = %+v", transaction)
		}
		entries := transaction.Entries()
		if len(entries) != 2 || entries[0].AccountID() != 1 || entries[0].Delta() != tt.delta ||
			entries[1].AccountID() != 9 || entries[1].Delta() != -tt.delta {
			t.Errorf("entries = %+v", entries)
		}

		if _, err := tt.post(newTransferRequest(t, "ref", user, usd, 50), user, 3, testTime); !errors.Is(err, ErrInvalidWorldAccount) {
			t.Errorf("world error = %v", err)
		}
		if _, err := tt.post(newTransferRequest(t, "ref", world, usd, 50), world, 3, testTime); !errors.Is(err, ErrInvalidTransferAccount) {
			t.Errorf("account error = %v", err)
		}
		if _, err := tt.post(newTransferRequest(t, "ref", user, usd, 0), world, 3, testTime); !errors.Is(err, ErrInvalidEntryDelta) {
			t.Errorf("zero error = %v", err)
		}
		if _, err := tt.post(account.Transfer{ExternalRef: "ref", Account: user}, world, 3, testTime); err == nil {
			t.Error("missing amount was posted")
		}
	}
}

func TestSupplyChangesOnlyThroughTransfers(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 10))
	users := []domain.Account{
		newFeeAccount(t, 11, domain.AccountTypeUser),
		newFeeAccount(t, 22, domain.AccountTypeUser),
	}
	world := newFeeAccount(t, 100, domain.AccountTypeWorld)
	fees := newFeeAccount(t, 99, domain.AccountTypeFee)
	assets := []domain.Asset{newAsset(t, "USD"), newAsset(t, "BTC")}
	balances := account.NewBalances()
	net := map[domain.Asset]int64{}
	held := map[domain.AccountID]map[domain.Asset]int64{}
	post := func(transaction Transaction, err error) {
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range transaction.Entries() {
			if held[entry.AccountID()] == nil {
				held[entry.AccountID()] = map[domain.Asset]int64{}
			}
			held[entry.AccountID()][entry.Asset()] += entry.Delta()
		}
	}

	for step := range 2_000 {
		user, asset := users[random.IntN(2)], assets[random.IntN(2)]
		request := newTransferRequest(t, strconv.Itoa(step), user, asset, 1+random.Int64N(1_000))
		switch random.IntN(3) {
		case 0:
			if _, err := balances.Deposit(request); err != nil {
				t.Fatal(err)
			}
			post(PostDeposit(request, world, int64(step+1), testTime))
			net[asset] += request.Amount.Units()
		case 1:
			if _, err := balances.Withdraw(request); errors.Is(err, domain.ErrInsufficientAvailable) {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			post(PostWithdrawal(request, world, int64(step+1), testTime))
			net[asset] -= request.Amount.Units()
		default:
			post(SettleTrade(newSettlementTrade(t, domain.OrderSide(1+random.IntN(2)), 30, 10), fees))
		}
		for _, asset := range assets {
			var total int64
			for id, amounts := range held {
				if id != world.ID() {
					total += amounts[asset]
				}
			}
			if total != net[asset] || held[world.ID()][asset] != -net[asset] {
				t.Fatalf("step %d: %s supply = %d, world = %d, want %d",
					step, asset.Code(), total, held[world.ID()][asset], net[asset])
			}
		}
	}
}
