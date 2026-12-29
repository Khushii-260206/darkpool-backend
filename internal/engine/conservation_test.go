package engine

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

type transferRequest struct {
	ref      string
	owner    domain.AccountID
	amount   domain.Amount
	withdraw bool
}

type conservationRun struct {
	*harness
	random      *rand.Rand
	supply      map[domain.Asset]int64
	world       map[domain.Asset]int64
	open        []domain.OrderID
	owners      map[domain.OrderID]domain.AccountID
	transfers   []transferRequest
	suspended   map[domain.AccountID]bool
	fills       int
	deposits    int
	withdrawals int
	duplicates  int
	rejections  int
}

var expectedRejections = []error{
	domain.ErrInsufficientAvailable,
	domain.ErrAccountNotActive,
	domain.ErrSymbolNotTrading,
	domain.ErrAmendQuantityNotAboveFilled,
	account.ErrAccountSuspended,
	account.ErrExternalRefConflict,
	matching.ErrSelfTrade,
	matching.ErrOrderNotOpen,
	matching.ErrPostOnlyWouldTrade,
	matching.ErrInsufficientLiquidity,
	ErrFeeAboveReserve,
}

func (r *conservationRun) allow(step int, err error) {
	r.t.Helper()
	if err == nil {
		return
	}
	for _, expected := range expectedRejections {
		if errors.Is(err, expected) {
			r.rejections++
			return
		}
	}
	r.t.Fatalf("step %d: %v", step, err)
}

func (r *conservationRun) user() domain.AccountID {
	return domain.AccountID(1 + r.random.IntN(3))
}

func (r *conservationRun) symbolFor() domain.Symbol {
	return []domain.Symbol{r.symbol, r.other}[r.random.IntN(2)]
}

func (r *conservationRun) filled(count int) {
	r.fills += count
	r.trades += int64(count)
}

func (r *conservationRun) transfer(step int) {
	asset := []domain.Asset{r.usd, r.btc, r.eth}[r.random.IntN(3)]
	request := transferRequest{
		ref:      fmt.Sprintf("transfer-%d", step),
		owner:    r.user(),
		amount:   r.amount(asset, 1+r.random.Int64N(5_000)),
		withdraw: r.random.IntN(2) == 0,
	}
	repeated := len(r.transfers) > 0 && r.random.IntN(4) == 0
	if repeated {
		request = r.transfers[r.random.IntN(len(r.transfers))]
	}
	apply, sign := r.engine.Deposit, int64(1)
	if request.withdraw {
		apply, sign = r.engine.Withdraw, -1
	}
	r.sequence++
	result, err := apply(request.ref, request.owner, request.amount, r.sequence, testTime)
	if repeated && err == nil && !result.Duplicate {
		r.t.Fatalf("step %d: %s was applied twice", step, request.ref)
	}
	switch {
	case err != nil:
		r.allow(step, err)
	case result.Duplicate:
		r.duplicates++
	default:
		r.transfers = append(r.transfers, request)
		r.supply[request.amount.Asset()] += sign * request.amount.Units()
		if sign > 0 {
			r.deposits++
		} else {
			r.withdrawals++
		}
	}
}

func (r *conservationRun) rates() matching.ExecutionMetadata {
	return r.execution(r.random.Int64N(maxFeeBPS+5), r.random.Int64N(maxFeeBPS+5))
}

func (r *conservationRun) submit(step int) {
	symbol, owner := r.symbolFor(), r.user()
	side := domain.OrderSide(1 + r.random.IntN(2))
	kind := r.random.IntN(10)
	price := 90 + r.random.Int64N(21)
	if kind == 0 {
		price = 0
	}
	order := r.order(symbol, domain.OrderID(step), owner, side, price, 1+r.random.Int64N(30))
	switch {
	case kind == 0 && side == domain.OrderSideBuy:
		capped, err := order.WithMaxPrice(r.price(symbol, 100+r.random.Int64N(11)))
		if err != nil {
			r.t.Fatal(err)
		}
		order = &capped
	case kind == 1 || kind == 2:
		tif, postOnly := domain.TimeInForceFOK, false
		if kind == 2 {
			tif, postOnly = domain.TimeInForceGTC, true
		}
		limit, _ := order.Price()
		changed, err := domain.NewOrder(order.ID(), "c", owner, symbol, side, domain.OrderTypeLimit,
			tif, &limit, order.Quantity(), postOnly, 1, testTime)
		if err != nil {
			r.t.Fatal(err)
		}
		order = &changed
	}
	result, err := r.engine.SubmitDetailed(context.Background(), order, r.rates())
	r.allow(step, err)
	r.filled(len(result.Trades))
	if _, resting := r.engine.reserver.Reservation(order.ID()); resting {
		r.open = append(r.open, order.ID())
		r.owners[order.ID()] = owner
	}
}

func (r *conservationRun) change(step int) {
	if len(r.open) == 0 {
		return
	}
	i := r.random.IntN(len(r.open))
	id := r.open[i]
	reservation, held := r.engine.reserver.Reservation(id)
	if !held {
		r.open = append(r.open[:i], r.open[i+1:]...)
		return
	}
	if r.random.IntN(2) == 0 {
		_, err := r.engine.Cancel(context.Background(), id, r.owners[id])
		r.allow(step, err)
		return
	}
	quantity, err := domain.NewQuantity(reservation.Symbol, 1+r.random.Int64N(30))
	if err != nil {
		r.t.Fatal(err)
	}
	result, err := r.engine.Amend(context.Background(), matching.Amendment{
		OrderID: id, AccountID: r.owners[id],
		Price: r.price(reservation.Symbol, 90+r.random.Int64N(21)), Quantity: quantity,
	}, r.rates())
	r.allow(step, err)
	r.filled(len(result.Trades))
}

func (r *conservationRun) toggle(step int) {
	if r.random.IntN(2) == 0 {
		status := domain.SymbolStatusTrading
		if r.random.IntN(4) == 0 {
			status = domain.SymbolStatusHalted
		}
		r.allow(step, r.engine.SetStatus(r.symbolFor().Code(), status))
		return
	}
	id := r.user()
	owner := newAccount(r.t, id, domain.AccountTypeUser)
	r.suspended[id] = !r.suspended[id] && r.random.IntN(3) == 0
	if r.suspended[id] {
		if err := owner.Suspend(); err != nil {
			r.t.Fatal(err)
		}
	}
	r.allow(step, r.engine.SetAccount(owner))
}

func (r *conservationRun) check(step int) {
	r.t.Helper()
	for _, transaction := range r.engine.TakeTransactions() {
		sums := map[domain.Asset]int64{}
		for _, entry := range transaction.Entries() {
			sums[entry.Asset()] += entry.Delta()
			if entry.AccountID() == r.engine.config.WorldAccount.ID() {
				r.world[entry.Asset()] += entry.Delta()
			}
		}
		for asset, sum := range sums {
			if sum != 0 {
				r.t.Fatalf("step %d: transaction is off by %d %s", step, sum, asset.Code())
			}
		}
	}
	for _, asset := range []domain.Asset{r.usd, r.btc, r.eth} {
		total := r.engine.CollectedFees(asset)
		for id := domain.AccountID(1); id <= 3; id++ {
			balance, _ := r.engine.Balance(id, asset)
			total += balance.Available().Units() + balance.Held().Units()
		}
		if total != r.supply[asset] || r.world[asset] != -r.supply[asset] {
			r.t.Fatalf("step %d: %s balances and fees = %d, world = %d, deposits less withdrawals = %d",
				step, asset.Code(), total, r.world[asset], r.supply[asset])
		}
	}
}

func TestConservationOverRandomStreams(t *testing.T) {
	modes := map[string]matching.SelfTradePrevention{
		"cancel newest":  matching.SelfTradeCancelNewest,
		"cancel oldest":  matching.SelfTradeCancelOldest,
		"decrement both": matching.SelfTradeDecrementBoth,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			for seed := range uint64(8) {
				r := &conservationRun{
					harness:   newHarness(t, matching.WithSelfTradePrevention(mode)),
					random:    rand.New(rand.NewPCG(seed, 64+uint64(mode))),
					supply:    map[domain.Asset]int64{},
					world:     map[domain.Asset]int64{},
					owners:    map[domain.OrderID]domain.AccountID{},
					suspended: map[domain.AccountID]bool{},
				}
				for step := 1; step <= 2_000; step++ {
					switch action := r.random.IntN(20); {
					case action < 5 || step < 40:
						r.transfer(step)
					case action < 9:
						r.change(step)
					case action == 9:
						r.toggle(step)
					default:
						r.submit(step)
					}
					r.check(step)
				}
				for what, count := range map[string]int{
					"fills": r.fills, "deposits": r.deposits, "withdrawals": r.withdrawals,
					"duplicates": r.duplicates, "rejections": r.rejections,
				} {
					if count < 20 {
						t.Fatalf("seed %d: only %d %s", seed, count, what)
					}
				}
			}
		})
	}
}
