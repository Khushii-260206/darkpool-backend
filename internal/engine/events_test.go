package engine

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

type projectedOrder struct {
	quantity int64
	open     int64
	filled   int64
}

type projection struct {
	t        *testing.T
	sequence int64
	balances map[heldAsset]BalanceChanged
	orders   map[domain.OrderID]*projectedOrder
	seen     map[EventType]int
}

type heldAsset struct {
	account domain.AccountID
	asset   string
}

func newProjection(t *testing.T) *projection {
	return &projection{
		t:        t,
		balances: map[heldAsset]BalanceChanged{},
		orders:   map[domain.OrderID]*projectedOrder{},
		seen:     map[EventType]int{},
	}
}

func (p *projection) apply(events []Event) {
	p.t.Helper()
	for _, event := range events {
		assertRoundTrip(p.t, event)
		p.sequence++
		if event.Sequence != p.sequence || event.Version != EventVersion {
			p.t.Fatalf("event %d version %d, want sequence %d", event.Sequence, event.Version, p.sequence)
		}
		p.seen[event.Type]++
		switch event.Type {
		case EventAccepted:
			p.accept(*event.Accepted)
		case EventTrade:
			trade := event.Trade
			for _, id := range []domain.OrderID{trade.MakerOrderID, trade.TakerOrderID} {
				order := p.orders[id]
				order.open -= trade.Quantity
				order.filled += trade.Quantity
			}
		case EventCanceled:
			order := p.orders[event.Canceled.OrderID]
			order.open -= event.Canceled.Quantity
			if order.open != event.Canceled.Remaining {
				p.t.Fatalf("event %d: order %d has %d open, event says %d",
					event.Sequence, event.Canceled.OrderID, order.open, event.Canceled.Remaining)
			}
		case EventBalanceChanged:
			change := *event.BalanceChanged
			p.balances[heldAsset{change.AccountID, change.Asset}] = change
		case EventRejected:
			if event.Rejected.Reason == "" || event.Rejected.Reason == string(matching.RejectInternalError) {
				p.t.Fatalf("event %d: rejection without a reason: %+v", event.Sequence, *event.Rejected)
			}
		}
	}
}

func assertRoundTrip(t *testing.T, event Event) {
	t.Helper()
	encoded, err := EncodeEvent(event)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeEvent(encoded)
	if err != nil || !reflect.DeepEqual(decoded, event) {
		t.Fatalf("round trip of %s = %+v, %v", encoded, decoded, err)
	}
}

func (p *projection) accept(accepted Accepted) {
	switch accepted.Command {
	case CommandPlaceOrder:
		p.orders[accepted.OrderID] = &projectedOrder{quantity: accepted.Quantity, open: accepted.Quantity}
	case CommandAmend:
		order := p.orders[accepted.OrderID]
		order.quantity, order.open = accepted.Quantity, accepted.Quantity-order.filled
	}
}

func (p *projection) check(r *conservationRun) {
	p.t.Helper()
	p.apply(r.engine.TakeEvents())
	for _, asset := range []domain.Asset{r.usd, r.btc, r.eth} {
		for id := domain.AccountID(1); id <= 3; id++ {
			balance, _ := r.engine.Balance(id, asset)
			got := p.balances[heldAsset{id, asset.Code()}]
			if got.Available != balance.Available().Units() || got.Held != balance.Held().Units() {
				p.t.Fatalf("account %d %s: events say %d/%d, engine has %d/%d", id, asset.Code(),
					got.Available, got.Held, balance.Available().Units(), balance.Held().Units())
			}
		}
		fees := p.balances[heldAsset{r.engine.config.FeeAccount.ID(), asset.Code()}]
		if fees.Available != r.engine.CollectedFees(asset) {
			p.t.Fatalf("%s fees: events say %d, engine has %d", asset.Code(), fees.Available, r.engine.CollectedFees(asset))
		}
	}
	for id, order := range p.orders {
		var resting int64
		for _, symbol := range []domain.Symbol{r.symbol, r.other} {
			if snapshot, exists := r.engine.Order(symbol.Code(), id); exists {
				resting = snapshot.RemainingQuantity
			}
		}
		if order.open != resting {
			p.t.Fatalf("order %d: events say %d open, book has %d", id, order.open, resting)
		}
	}
}

func TestEventsAloneRebuildBalancesAndOpenOrders(t *testing.T) {
	modes := map[string]matching.SelfTradePrevention{
		"cancel newest":  matching.SelfTradeCancelNewest,
		"cancel oldest":  matching.SelfTradeCancelOldest,
		"decrement both": matching.SelfTradeDecrementBoth,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			for seed := range uint64(4) {
				r := &conservationRun{
					harness:   newHarness(t, matching.WithSelfTradePrevention(mode)),
					random:    rand.New(rand.NewPCG(seed, 68+uint64(mode))),
					supply:    map[domain.Asset]int64{},
					owners:    map[domain.OrderID]domain.AccountID{},
					suspended: map[domain.AccountID]bool{},
				}
				p := newProjection(t)
				for step := 1; step <= 1_500; step++ {
					switch action := r.random.IntN(20); {
					case action < 4 || step < 40:
						r.transfer(step)
					case action < 9:
						r.change(step)
					case action == 9:
						r.toggle(step)
					default:
						r.submit(step)
					}
					p.check(r)
				}
				for _, eventType := range []EventType{
					EventAccepted, EventRejected, EventTrade, EventCanceled, EventBalanceChanged,
				} {
					if p.seen[eventType] < 20 {
						t.Fatalf("seed %d: only %d %s events", seed, p.seen[eventType], eventType)
					}
				}
			}
		})
	}
}

func TestEventsFollowTheOrderTheyHappened(t *testing.T) {
	h := newHarness(t)
	h.deposit(1, h.btc, 5)
	h.deposit(2, h.usd, 1_000)
	h.mustSubmit(h.order(h.symbol, 1, 1, domain.OrderSideSell, 100, 5))
	h.engine.TakeEvents()

	taker := h.order(h.symbol, 2, 2, domain.OrderSideBuy, 0, 8)
	capped, err := taker.WithMaxPrice(h.price(h.symbol, 100))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.engine.SubmitDetailed(context.Background(), &capped, h.execution(100, 0)); err != nil {
		t.Fatal(err)
	}

	events := h.engine.TakeEvents()
	var got []EventType
	for _, event := range events {
		got = append(got, event.Type)
	}
	want := []EventType{
		EventAccepted, EventTrade, EventCanceled,
		EventBalanceChanged, EventBalanceChanged, EventBalanceChanged, EventBalanceChanged, EventBalanceChanged,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if canceled := *events[2].Canceled; canceled.OrderID != 2 || canceled.Quantity != 3 || canceled.Remaining != 0 {
		t.Errorf("canceled = %+v", canceled)
	}
	if len(h.engine.TakeEvents()) != 0 {
		t.Error("events were returned twice")
	}

	data, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []Event
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, events) {
		t.Errorf("decoded = %+v", decoded)
	}
}
