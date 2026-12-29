package engine

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/sequencer"
)

var (
	_ sequencer.DetailedExecutor = (*Engine)(nil)
	_ sequencer.Canceller        = (*Engine)(nil)
	_ sequencer.Amender          = (*Engine)(nil)

	testTime = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
)

const maxFeeBPS = 100

type harness struct {
	t        *testing.T
	engine   *Engine
	btc      domain.Asset
	eth      domain.Asset
	usd      domain.Asset
	symbol   domain.Symbol
	other    domain.Symbol
	refs     int
	sequence int64
	trades   int64
}

func newAccount(t *testing.T, id domain.AccountID, accountType domain.AccountType) domain.Account {
	t.Helper()
	owner, err := domain.NewAccountWithTypeAt(id, accountType, testTime)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func newAsset(t *testing.T, code string) domain.Asset {
	t.Helper()
	asset, err := domain.NewAsset(code, code, 0)
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

func newHarness(t *testing.T, options ...matching.EngineOption) *harness {
	t.Helper()
	h := &harness{t: t, btc: newAsset(t, "BTC"), eth: newAsset(t, "ETH"), usd: newAsset(t, "USD")}
	var err error
	if h.symbol, err = domain.NewSymbol("BTC-USD", h.btc, h.usd, 1, 1); err != nil {
		t.Fatal(err)
	}
	if h.other, err = domain.NewSymbol("ETH-USD", h.eth, h.usd, 1, 1); err != nil {
		t.Fatal(err)
	}
	h.engine, err = New(Config{
		FeeAccount:   newAccount(t, 900, domain.AccountTypeFee),
		WorldAccount: newAccount(t, 901, domain.AccountTypeWorld),
		MaxFeeBPS:    maxFeeBPS,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []domain.Symbol{h.symbol, h.other} {
		if err := h.engine.AddMarket(symbol, options...); err != nil {
			t.Fatal(err)
		}
	}
	for id := domain.AccountID(1); id <= 3; id++ {
		if err := h.engine.SetAccount(newAccount(t, id, domain.AccountTypeUser)); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *harness) amount(asset domain.Asset, units int64) domain.Amount {
	h.t.Helper()
	amount, err := domain.NewAmount(asset, units)
	if err != nil {
		h.t.Fatal(err)
	}
	return amount
}

func (h *harness) deposit(id domain.AccountID, asset domain.Asset, units int64) {
	h.t.Helper()
	h.refs++
	h.sequence++
	if _, err := h.engine.Deposit(strconv.Itoa(h.refs), id, h.amount(asset, units), h.sequence, testTime); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) order(
	symbol domain.Symbol,
	id domain.OrderID,
	accountID domain.AccountID,
	side domain.OrderSide,
	price, units int64,
) *domain.Order {
	h.t.Helper()
	quantity, err := domain.NewQuantity(symbol, units)
	if err != nil {
		h.t.Fatal(err)
	}
	orderType, tif := domain.OrderTypeMarket, domain.TimeInForceIOC
	var limit *domain.Price
	if price > 0 {
		value := h.price(symbol, price)
		orderType, tif, limit = domain.OrderTypeLimit, domain.TimeInForceGTC, &value
	}
	order, err := domain.NewOrder(id, "c", accountID, symbol, side, orderType, tif, limit, quantity, false, 1, testTime)
	if err != nil {
		h.t.Fatal(err)
	}
	return &order
}

func (h *harness) price(symbol domain.Symbol, units int64) domain.Price {
	h.t.Helper()
	price, err := domain.NewPrice(symbol, units)
	if err != nil {
		h.t.Fatal(err)
	}
	return price
}

func (h *harness) execution(takerBPS, makerBPS int64) matching.ExecutionMetadata {
	h.sequence++
	return matching.ExecutionMetadata{
		FirstTradeID: domain.TradeID(h.trades + 1), Sequence: h.sequence, ExecutedAt: testTime,
		TakerFeeBPS: takerBPS, MakerFeeBPS: makerBPS,
	}
}

func (h *harness) submit(order *domain.Order) (matching.ProcessResult, error) {
	result, err := h.engine.SubmitDetailed(context.Background(), order, h.execution(100, 50))
	h.trades += int64(len(result.Trades))
	return result, err
}

func (h *harness) mustSubmit(order *domain.Order) matching.ProcessResult {
	h.t.Helper()
	result, err := h.submit(order)
	if err != nil {
		h.t.Fatal(err)
	}
	return result
}

func (h *harness) assertBalance(id domain.AccountID, asset domain.Asset, available, held int64) {
	h.t.Helper()
	balance, _ := h.engine.Balance(id, asset)
	if balance.Available().Units() != available || balance.Held().Units() != held {
		h.t.Fatalf("account %d %s = %d/%d, want %d/%d", id, asset.Code(),
			balance.Available().Units(), balance.Held().Units(), available, held)
	}
}

type state struct {
	Balances []domain.Balance
	Fees     int64
	Orders   map[domain.OrderID]int64
	Reserved map[domain.OrderID]int64
	Postings int
}

func (h *harness) state() state {
	s := state{
		Fees:     h.engine.CollectedFees(h.usd),
		Orders:   map[domain.OrderID]int64{},
		Reserved: map[domain.OrderID]int64{},
		Postings: len(h.engine.postings),
	}
	for id := domain.AccountID(1); id <= 3; id++ {
		for _, asset := range []domain.Asset{h.usd, h.btc, h.eth} {
			balance, _ := h.engine.Balance(id, asset)
			s.Balances = append(s.Balances, balance)
		}
	}
	for id := domain.OrderID(1); id <= 20; id++ {
		if order, ok := h.engine.Order("BTC-USD", id); ok {
			s.Orders[id] = order.RemainingQuantity
		}
		if reservation, ok := h.engine.reserver.Reservation(id); ok {
			s.Reserved[id] = reservation.Amount.Units()
		}
	}
	return s
}

func (h *harness) assertUnchanged(before state) {
	h.t.Helper()
	if after := h.state(); !reflect.DeepEqual(before, after) {
		h.t.Fatalf("state changed:\n%+v\n%+v", before, after)
	}
}

func TestTradeMovesBalancesAsTheLedgerSays(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.usd, 100_000)
	h.deposit(2, h.btc, 50)

	h.mustSubmit(h.order(h.symbol, 1, 2, domain.OrderSideSell, 900, 10))
	result := h.mustSubmit(h.order(h.symbol, 2, 1, domain.OrderSideBuy, 1_000, 10))
	if len(result.Trades) != 1 {
		t.Fatalf("trades = %v", result.Trades)
	}
	h.assertBalance(1, h.usd, 100_000-9_000-90, 0)
	h.assertBalance(1, h.btc, 10, 0)
	h.assertBalance(2, h.btc, 40, 0)
	h.assertBalance(2, h.usd, 9_000-45, 0)
	if fees := h.engine.CollectedFees(h.usd); fees != 135 {
		t.Errorf("fees = %d", fees)
	}
	if got := len(h.engine.TakeTransactions()); got != 3 {
		t.Errorf("transactions = %d, want 2 deposits and 1 trade", got)
	}
	if got := len(h.engine.TakeTransactions()); got != 0 {
		t.Errorf("transactions after take = %d", got)
	}
}

func TestRejectedCommandChangesNothing(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.usd, 10_000)
	h.deposit(2, h.btc, 50)
	h.mustSubmit(h.order(h.symbol, 1, 2, domain.OrderSideSell, 1_000, 5))

	postOnly := func() *domain.Order {
		quantity, err := domain.NewQuantity(h.symbol, 1)
		if err != nil {
			t.Fatal(err)
		}
		price := h.price(h.symbol, 1_000)
		order, err := domain.NewOrder(2, "p", 1, h.symbol, domain.OrderSideBuy, domain.OrderTypeLimit,
			domain.TimeInForceGTC, &price, quantity, true, 1, testTime)
		if err != nil {
			t.Fatal(err)
		}
		return &order
	}
	fok := h.order(h.symbol, 3, 1, domain.OrderSideBuy, 1_000, 6)
	quantity := fok.Quantity()
	price, _ := fok.Price()
	killed, err := domain.NewOrder(3, "f", 1, h.symbol, domain.OrderSideBuy, domain.OrderTypeLimit,
		domain.TimeInForceFOK, &price, quantity, false, 1, testTime)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		order *domain.Order
		err   error
	}{
		{"post only would trade", postOnly(), matching.ErrPostOnlyWouldTrade},
		{"fill or kill", &killed, matching.ErrInsufficientLiquidity},
		{"overdraft", h.order(h.symbol, 4, 1, domain.OrderSideBuy, 1_000, 100), domain.ErrInsufficientAvailable},
		{"duplicate ID", h.order(h.symbol, 1, 1, domain.OrderSideBuy, 1, 1), domain.ErrAlreadyReserved},
		{"unknown account", h.order(h.symbol, 5, 77, domain.OrderSideBuy, 1, 1), ErrUnknownAccount},
		{"no order", nil, matching.ErrNilOrder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := h.state()
			if _, err := h.submit(tt.order); !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			h.assertUnchanged(before)
			if tt.order != nil && tt.order.Status() != domain.OrderStatusNew {
				t.Errorf("status = %v", tt.order.Status())
			}
		})
	}
}

func TestFeeRatesAboveTheReserveAreRefusedBeforeMatching(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.usd, 10_000)
	h.deposit(2, h.btc, 50)
	h.mustSubmit(h.order(h.symbol, 1, 1, domain.OrderSideBuy, 1_000, 5))
	before := h.state()

	for _, rates := range [][2]int64{{maxFeeBPS + 1, 0}, {0, maxFeeBPS + 1}} {
		ask := h.order(h.symbol, 2, 2, domain.OrderSideSell, 1_000, 5)
		_, err := h.engine.SubmitDetailed(context.Background(), ask, h.execution(rates[0], rates[1]))
		if !errors.Is(err, ErrFeeAboveReserve) || !errors.Is(err, domain.ErrInvalidFeeRate) {
			t.Fatalf("rates %v error = %v", rates, err)
		}
		h.assertUnchanged(before)
	}
}

func TestFailedSettlementUndoesEveryEarlierStep(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.usd, 100_000)
	h.deposit(2, h.btc, 5)
	h.deposit(3, h.btc, 5)
	h.deposit(3, h.usd, math.MaxInt64-100)
	h.mustSubmit(h.order(h.symbol, 1, 2, domain.OrderSideSell, 1_000, 5))
	h.mustSubmit(h.order(h.symbol, 2, 3, domain.OrderSideSell, 1_001, 5))
	before := h.state()

	taker := h.order(h.symbol, 3, 1, domain.OrderSideBuy, 1_001, 10)
	result, err := h.submit(taker)
	if !errors.Is(err, domain.ErrBalanceOverflow) || len(result.Trades) != 0 {
		t.Fatalf("Submit() = %+v, %v", result, err)
	}
	h.assertUnchanged(before)
	if taker.Status() != domain.OrderStatusNew {
		t.Errorf("status = %v", taker.Status())
	}

	h.mustSubmit(h.order(h.symbol, 4, 1, domain.OrderSideBuy, 1_000, 5))
	h.assertBalance(1, h.btc, 5, 0)
}

func TestAmendAndCancel(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.deposit(1, h.usd, 10_100)
	h.mustSubmit(h.order(h.symbol, 1, 1, domain.OrderSideBuy, 1_000, 5))
	h.assertBalance(1, h.usd, 5_050, 5_050)

	amend := func(price, units int64) error {
		quantity, err := domain.NewQuantity(h.symbol, units)
		if err != nil {
			t.Fatal(err)
		}
		_, err = h.engine.Amend(ctx, matching.Amendment{
			OrderID: 1, AccountID: 1, Price: h.price(h.symbol, price), Quantity: quantity,
		}, h.execution(100, 50))
		return err
	}
	before := h.state()
	if err := amend(1_000, 11); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Fatalf("overdraft amend error = %v", err)
	}
	h.assertUnchanged(before)
	if err := h.engine.SetStatus("BTC-USD", domain.SymbolStatusHalted); err != nil {
		t.Fatal(err)
	}
	if err := amend(900, 5); !errors.Is(err, domain.ErrSymbolNotTrading) {
		t.Fatalf("halted amend error = %v", err)
	}
	h.assertUnchanged(before)
	if err := amend(1_000, 2); err != nil {
		t.Fatal(err)
	}
	h.assertBalance(1, h.usd, 8_080, 2_020)

	if _, err := h.engine.Cancel(ctx, 1, 2); !errors.Is(err, matching.ErrOrderNotOpen) {
		t.Fatalf("other account cancel error = %v", err)
	}
	if _, err := h.engine.Cancel(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	h.assertBalance(1, h.usd, 10_100, 0)
	if _, err := h.engine.Cancel(ctx, 1, 1); !errors.Is(err, matching.ErrOrderNotOpen) {
		t.Fatalf("repeat cancel error = %v", err)
	}
}

func TestSelfTradeKeepsItsResult(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.usd, 10_000)
	h.deposit(1, h.btc, 5)
	h.mustSubmit(h.order(h.symbol, 1, 1, domain.OrderSideSell, 100, 5))

	taker := h.order(h.symbol, 2, 1, domain.OrderSideBuy, 100, 5)
	if _, err := h.submit(taker); !errors.Is(err, matching.ErrSelfTrade) {
		t.Fatalf("error = %v", err)
	}
	if taker.Status() != domain.OrderStatusCancelled {
		t.Errorf("status = %v", taker.Status())
	}
	h.assertBalance(1, h.usd, 10_000, 0)
	h.assertBalance(1, h.btc, 0, 5)
}

func TestWorksBehindTheSequencer(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.deposit(1, h.usd, 10_000)
	h.deposit(2, h.btc, 5)
	seq, err := sequencer.New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, order := range []*domain.Order{
		h.order(h.symbol, 1, 2, domain.OrderSideSell, 100, 5),
		h.order(h.symbol, 2, 1, domain.OrderSideBuy, 100, 5),
	} {
		_, sequence, err := seq.ExecuteDetailed(ctx, h.engine, order, testTime, 100, 50, nil)
		if err != nil || sequence != int64(i+1) {
			t.Fatalf("ExecuteDetailed() = %d, %v", sequence, err)
		}
	}
	h.assertBalance(1, h.btc, 5, 0)
}

func TestSetupRejections(t *testing.T) {
	h := newHarness(t)
	fee := newAccount(t, 900, domain.AccountTypeFee)
	world := newAccount(t, 901, domain.AccountTypeWorld)
	for name, config := range map[string]Config{
		"no fee account": {WorldAccount: world},
		"swapped":        {FeeAccount: world, WorldAccount: fee},
		"same ID":        {FeeAccount: fee, WorldAccount: newAccount(t, 900, domain.AccountTypeWorld)},
	} {
		if _, err := New(config); !errors.Is(err, ErrInvalidSystemAccounts) {
			t.Errorf("%s error = %v", name, err)
		}
	}
	if err := h.engine.AddMarket(h.symbol); !errors.Is(err, ErrDuplicateMarket) {
		t.Errorf("AddMarket() error = %v", err)
	}
	for _, owner := range []domain.Account{fee, newAccount(t, 900, domain.AccountTypeUser)} {
		if err := h.engine.SetAccount(owner); !errors.Is(err, domain.ErrInvalidOrderAccount) {
			t.Errorf("SetAccount() error = %v", err)
		}
	}
	if err := h.engine.SetStatus("NOPE", domain.SymbolStatusHalted); !errors.Is(err, ErrUnknownMarket) {
		t.Errorf("SetStatus() error = %v", err)
	}
	if _, err := h.engine.Depth("NOPE", 1); !errors.Is(err, ErrUnknownMarket) {
		t.Errorf("Depth() error = %v", err)
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.engine.SubmitDetailed(done, nil, h.execution(0, 0)); !errors.Is(err, context.Canceled) {
		t.Errorf("Submit() error = %v", err)
	}
	if _, err := h.engine.Deposit("x", 77, h.amount(h.usd, 1), 1, testTime); !errors.Is(err, ErrUnknownAccount) {
		t.Errorf("Deposit() error = %v", err)
	}
}
