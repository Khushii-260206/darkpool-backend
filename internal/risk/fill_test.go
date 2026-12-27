package risk

import (
	"errors"
	"math/rand/v2"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func (f fixture) otherTrader(t *testing.T, id domain.AccountID, quote, base int64) fixture {
	t.Helper()
	owner, err := domain.NewAccountAt(id, testTime)
	if err != nil {
		t.Fatal(err)
	}
	f.owner = owner
	for asset, units := range map[domain.Asset]int64{f.symbol.QuoteAsset(): quote, f.symbol.BaseAsset(): base} {
		if units == 0 {
			continue
		}
		amount, err := domain.NewAmount(asset, units)
		if err != nil {
			t.Fatal(err)
		}
		ref := asset.Code() + id.String()
		if _, err := f.balances.Deposit(account.Transfer{ExternalRef: ref, Account: owner, Amount: amount}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestBuyerIsRefundedPriceImprovement(t *testing.T) {
	f := newFixture(t, 10_000, 100)
	seller := f.otherTrader(t, 2, 0, 10)
	engine := newEngine(t, f)

	ask := seller.order(t, 1, domain.OrderSideSell, 90, 4)
	if _, err := f.reserver.ReserveSell(seller.owner, ask); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Process(ask, matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 1, ExecutedAt: testTime}); err != nil {
		t.Fatal(err)
	}
	bid := f.order(t, 2, domain.OrderSideBuy, 100, 10)
	if _, err := f.reserver.ReserveBuy(f.owner, bid); err != nil {
		t.Fatal(err)
	}
	f.assertFunds(t, 8_990, 1_010)
	trades, err := engine.Process(bid, matching.ExecutionMetadata{FirstTradeID: 1, Sequence: 2, ExecutedAt: testTime})
	if err != nil || len(trades) != 1 {
		t.Fatalf("Process() = %v, %v", trades, err)
	}

	settlement, err := f.reserver.ApplyTrade(trades[0])
	if err != nil {
		t.Fatal(err)
	}
	if settlement.Buyer.Amount.Units() != 360 || settlement.Buyer.Released.Units() != 44 {
		t.Errorf("buyer = %+v", settlement.Buyer)
	}
	if settlement.Seller.Amount.Units() != 4 || settlement.Seller.Released.Units() != 0 {
		t.Errorf("seller = %+v", settlement.Seller)
	}
	remaining, exists := f.reserver.Reservation(2)
	if !exists || remaining.Remaining != 6 || remaining.Amount.Units() != 606 {
		t.Errorf("buy reservation = %+v", remaining)
	}
	if _, exists := f.reserver.Reservation(1); exists {
		t.Error("filled sell order kept its reservation")
	}
	f.assertFunds(t, 9_034, 606+360)

	if _, err := f.reserver.ApplyTrade(trades[0]); !errors.Is(err, ErrTradeAlreadyApplied) {
		t.Errorf("repeat error = %v", err)
	}
	f.assertFunds(t, 9_034, 606+360)
}

func TestResize(t *testing.T) {
	f := newFixture(t, 1_000, 0)
	order := f.order(t, 1, domain.OrderSideBuy, 100, 5)
	if _, err := f.reserver.ReserveBuy(f.owner, order); err != nil {
		t.Fatal(err)
	}
	if err := order.Open(); err != nil {
		t.Fatal(err)
	}
	snapshot := orderbook.SnapshotOf(*order)

	for _, step := range []struct{ units, held int64 }{{8, 800}, {2, 200}, {2, 200}} {
		snapshot.RemainingQuantity = step.units
		if err := f.reserver.Resize(f.owner, snapshot); err != nil {
			t.Fatal(err)
		}
		f.assertFunds(t, 1_000-step.held, step.held)
	}
	snapshot.RemainingQuantity = 11
	if err := f.reserver.Resize(f.owner, snapshot); !errors.Is(err, domain.ErrInsufficientAvailable) {
		t.Errorf("overdraft error = %v", err)
	}
	f.assertFunds(t, 800, 200)

	snapshot.Status = domain.OrderStatusCancelled
	if err := f.reserver.Resize(f.owner, snapshot); !errors.Is(err, ErrOrderNotResizable) {
		t.Errorf("canceled error = %v", err)
	}
	snapshot.Status = domain.OrderStatusFilled
	if err := f.reserver.Resize(f.owner, snapshot); err != nil {
		t.Fatal(err)
	}
	f.assertFunds(t, 1_000, 0)
	if err := f.reserver.Resize(f.owner, snapshot); err != nil {
		t.Errorf("repeat filled error = %v", err)
	}
	snapshot.Status = domain.OrderStatusOpen
	if err := f.reserver.Resize(f.owner, snapshot); !errors.Is(err, ErrNoReservation) {
		t.Errorf("missing error = %v", err)
	}
}

type session struct {
	t        *testing.T
	random   *rand.Rand
	engine   *matching.Engine
	traders  []fixture
	reserver *Reserver
	open     map[domain.OrderID]fixture
	unpaid   map[domain.AccountID]map[domain.Asset]int64
	sequence int64
	trades   int64
}

const (
	sessionQuote = 1_000_000
	sessionBase  = 10_000
)

func (s *session) execution() matching.ExecutionMetadata {
	s.sequence++
	return matching.ExecutionMetadata{FirstTradeID: domain.TradeID(s.trades + 1), Sequence: s.sequence, ExecutedAt: testTime}
}

func (s *session) settle(trades []domain.Trade, adjustments []matching.Adjustment) {
	for _, trade := range trades {
		settlement, err := s.reserver.ApplyTrade(trade)
		if err != nil {
			s.t.Fatal(err)
		}
		s.trades++
		if _, held := s.reserver.Reservation(trade.MakerOrderID()); !held {
			delete(s.open, trade.MakerOrderID())
		}
		for _, side := range []Settlement{settlement.Buyer, settlement.Seller} {
			if s.unpaid[side.AccountID] == nil {
				s.unpaid[side.AccountID] = map[domain.Asset]int64{}
			}
			s.unpaid[side.AccountID][side.Amount.Asset()] += side.Amount.Units()
		}
	}
	for _, adjustment := range adjustments {
		s.finish(adjustment.Order)
	}
}

func (s *session) finish(order orderbook.OrderSnapshot) {
	var err error
	var owner domain.Account
	for _, trader := range s.traders {
		if trader.owner.ID() == order.AccountID {
			owner = trader.owner
		}
	}
	switch order.Status {
	case domain.OrderStatusCancelled, domain.OrderStatusRejected:
		if _, held := s.reserver.Reservation(order.ID); held {
			_, err = s.reserver.Release(order)
		}
		delete(s.open, order.ID)
	case domain.OrderStatusFilled:
		err = s.reserver.Resize(owner, order)
		delete(s.open, order.ID)
	default:
		err = s.reserver.Resize(owner, order)
	}
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) submit(id domain.OrderID) {
	trader := s.traders[s.random.IntN(len(s.traders))]
	side := domain.OrderSide(1 + s.random.IntN(2))
	price, units := 90+s.random.Int64N(21), 1+s.random.Int64N(20)
	market := s.random.IntN(8) == 0
	if market {
		price = 0
	}
	order := trader.order(s.t, id, side, price, units)
	if market && side == domain.OrderSideBuy {
		maxPrice, err := domain.NewPrice(trader.symbol, 100+s.random.Int64N(11))
		if err != nil {
			s.t.Fatal(err)
		}
		capped, err := order.WithMaxPrice(maxPrice)
		if err != nil {
			s.t.Fatal(err)
		}
		order = &capped
	}
	reserve := s.reserver.ReserveBuy
	if side == domain.OrderSideSell {
		reserve = s.reserver.ReserveSell
	}
	if _, err := reserve(trader.owner, order); errors.Is(err, domain.ErrInsufficientAvailable) {
		return
	} else if err != nil {
		s.t.Fatal(err)
	}
	result, err := s.engine.ProcessDetailed(order, s.execution())
	if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
		s.t.Fatal(err)
	}
	s.settle(result.Trades, result.Adjustments)
	s.open[id] = trader
	s.finish(orderbook.SnapshotOf(*order))
}

func (s *session) pick() (domain.OrderID, fixture, bool) {
	var best domain.OrderID
	skip := s.random.IntN(len(s.open) + 1)
	for id := domain.OrderID(1); skip >= 0 && len(s.open) > 0; id++ {
		if _, exists := s.open[id]; exists {
			best = id
			skip--
		}
		if id > 10_000 {
			break
		}
	}
	trader, exists := s.open[best]
	return best, trader, exists
}

func (s *session) cancel() {
	id, trader, exists := s.pick()
	if !exists {
		return
	}
	snapshot, err := s.engine.Cancel(id, trader.owner.ID())
	if err != nil {
		s.t.Fatal(err)
	}
	s.finish(snapshot)
}

func (s *session) amend(book *orderbook.OrderBook) {
	id, trader, exists := s.pick()
	if !exists {
		return
	}
	before, resting := book.GetOrderSnapshot(id)
	if !resting {
		s.t.Fatalf("order %d is not resting", id)
	}
	price, err := domain.NewPrice(trader.symbol, 90+s.random.Int64N(21))
	if err != nil {
		s.t.Fatal(err)
	}
	quantity, err := domain.NewQuantity(trader.symbol, before.FilledUnits+1+s.random.Int64N(20))
	if err != nil {
		s.t.Fatal(err)
	}
	intended := before
	intended.Price, intended.RemainingQuantity = price, quantity.Units()-before.FilledUnits
	if err := s.reserver.Resize(trader.owner, intended); errors.Is(err, domain.ErrInsufficientAvailable) {
		return
	} else if err != nil {
		s.t.Fatal(err)
	}
	result, err := s.engine.Amend(
		matching.Amendment{OrderID: id, AccountID: trader.owner.ID(), Price: price, Quantity: quantity},
		s.execution(),
	)
	if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
		s.t.Fatal(err)
	}
	s.settle(result.Trades, result.Adjustments)
	s.finish(result.Order)
}

func (s *session) check(book *orderbook.OrderBook, step int) {
	held := map[domain.AccountID]map[domain.Asset]int64{}
	for id, trader := range s.open {
		order, resting := book.GetOrderSnapshot(id)
		reservation, exists := s.reserver.Reservation(id)
		if !resting || !exists || reservation.Remaining != order.RemainingQuantity {
			s.t.Fatalf("step %d: order %d resting %v, reservation %+v", step, id, resting, reservation)
		}
		if held[trader.owner.ID()] == nil {
			held[trader.owner.ID()] = map[domain.Asset]int64{}
		}
		held[trader.owner.ID()][reservation.Amount.Asset()] += reservation.Amount.Units()
	}
	if len(s.reserver.reservations) != len(s.open) {
		s.t.Fatalf("step %d: %d reservations for %d open orders", step, len(s.reserver.reservations), len(s.open))
	}
	for _, trader := range s.traders {
		id := trader.owner.ID()
		for asset, total := range map[domain.Asset]int64{trader.symbol.QuoteAsset(): sessionQuote, trader.symbol.BaseAsset(): sessionBase} {
			balance, _ := trader.balances.Balance(id, asset)
			want := held[id][asset] + s.unpaid[id][asset]
			if balance.Held().Units() != want || balance.Available().Units()+want != total {
				s.t.Fatalf("step %d: account %d %s = %d/%d, want held %d",
					step, id, asset.Code(), balance.Available().Units(), balance.Held().Units(), want)
			}
		}
	}
}

func TestReservationsStayExactOverRandomCommands(t *testing.T) {
	modes := map[string]matching.SelfTradePrevention{
		"cancel newest":  matching.SelfTradeCancelNewest,
		"cancel oldest":  matching.SelfTradeCancelOldest,
		"decrement both": matching.SelfTradeDecrementBoth,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 0, 37)
			book, err := orderbook.NewOrderBook(f.symbol)
			if err != nil {
				t.Fatal(err)
			}
			engine, err := matching.NewEngine(book, matching.WithSelfTradePrevention(mode))
			if err != nil {
				t.Fatal(err)
			}
			s := &session{
				t: t, random: rand.New(rand.NewPCG(5, uint64(mode))), engine: engine, reserver: f.reserver,
				open: map[domain.OrderID]fixture{}, unpaid: map[domain.AccountID]map[domain.Asset]int64{},
			}
			for id := domain.AccountID(1); id <= 3; id++ {
				s.traders = append(s.traders, f.otherTrader(t, id, sessionQuote, sessionBase))
			}
			for step := 1; step <= 3_000; step++ {
				switch s.random.IntN(6) {
				case 0:
					s.cancel()
				case 1:
					s.amend(book)
				default:
					s.submit(domain.OrderID(step))
				}
				s.check(book, step)
			}
			if s.trades < 500 {
				t.Fatalf("only %d trades", s.trades)
			}
		})
	}
}
