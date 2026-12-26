package matching

import (
	"math/rand/v2"
	"slices"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

const (
	oracleSequences = 10_000
	oracleCommands  = 40
)

func engineState(t *testing.T, book *orderbook.OrderBook) [2][]oracleOrder {
	t.Helper()
	var state [2][]oracleOrder
	for i, side := range []domain.OrderSide{domain.OrderSideSell, domain.OrderSideBuy} {
		snapshots, err := book.OpposingOrderSnapshots(side)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range snapshots {
			state[i] = append(state[i], oracleOrder{id: s.ID, account: s.AccountID, price: s.Price.Units(), quantity: s.Quantity.Units(), filled: s.FilledUnits, status: s.Status})
		}
	}
	return state
}

func engineTrades(trades []domain.Trade) []oracleTrade {
	result := []oracleTrade{}
	for _, trade := range trades {
		result = append(result, oracleTrade{trade.MakerOrderID(), trade.TakerOrderID(), trade.Price().Units(), trade.Quantity().Units()})
	}
	return result
}

func randomOrder(random *rand.Rand, id domain.OrderID) oracleOrder {
	order := oracleOrder{
		id:       id,
		account:  domain.AccountID(1 + random.IntN(4)),
		side:     domain.OrderSide(1 + random.IntN(2)),
		tif:      domain.TimeInForceGTC,
		price:    int64(97+random.IntN(7)) * 1000,
		quantity: int64(2+random.IntN(10)) * 100,
	}
	switch random.IntN(10) {
	case 0:
		order.market, order.tif, order.price = true, domain.TimeInForceIOC, 0
	case 1:
		order.market, order.tif, order.price = true, domain.TimeInForceFOK, 0
	case 2:
		order.tif = domain.TimeInForceIOC
	case 3:
		order.tif = domain.TimeInForceFOK
	case 4:
		order.postOnly = true
	}
	return order
}

func TestEngineAgreesWithOracle(t *testing.T) {
	seen := map[RejectCode]int{}
	trades, amends := 0, 0
	sequences := uint64(oracleSequences)
	if testing.Short() {
		sequences /= 20
	}
	for seed := range sequences {
		random := rand.New(rand.NewPCG(seed, 47))
		mode := SelfTradePrevention(seed % 3)
		bandBPS := []uint32{0, 200}[seed/3%2]
		symbol := newRejectSymbol(t, "BTC", bandBPS, domain.SymbolStatusTrading)
		book, err := orderbook.NewOrderBook(symbol)
		if err != nil {
			t.Fatal(err)
		}
		engine, err := NewEngine(book, WithSelfTradePrevention(mode))
		if err != nil {
			t.Fatal(err)
		}
		reference, err := domain.NewPrice(symbol, 100_000)
		if err != nil {
			t.Fatal(err)
		}
		model := &oracle{mode: mode, bandBPS: int64(bandBPS), reference: reference.Units(), minimum: int64(symbol.MinQuantity())}
		ids := []domain.OrderID{}
		accounts := map[domain.OrderID]domain.AccountID{}
		filled := map[domain.OrderID]int64{}
		tradedUnits := map[domain.OrderID]int64{}

		for step := range oracleCommands {
			execution := newMatchingTestExecution()
			execution.ReferencePrice = &reference
			var got []domain.Trade
			var want []oracleTrade
			var gotCode, wantCode RejectCode

			switch action := random.IntN(20); {
			case model.halted && random.IntN(4) == 0 || !model.halted && random.IntN(50) == 0:
				model.halted = !model.halted
				status := domain.SymbolStatusTrading
				if model.halted {
					status = domain.SymbolStatusHalted
				}
				if err := engine.SetStatus(status); err != nil {
					t.Fatal(err)
				}
			case action <= 2 && len(ids) > 0:
				id := ids[random.IntN(len(ids))]
				account := accounts[id]
				if random.IntN(10) == 0 {
					account = account%4 + 1
				}
				_, err := engine.Cancel(id, account)
				gotCode, wantCode = RejectCodeFor(err), model.cancel(id, account)
			case action <= 6 && len(ids) > 0:
				id := ids[random.IntN(len(ids))]
				if len(model.resting) > 0 && random.IntN(3) > 0 {
					id = model.resting[random.IntN(len(model.resting))].id
				}
				price, quantity := int64(97+random.IntN(7))*1000, int64(1+random.IntN(12))*100
				if at := model.find(id); at >= 0 && random.IntN(2) == 0 {
					price = model.resting[at].price
				}
				result, err := engine.Amend(amendment(t, symbol, id, accounts[id], price, quantity), execution)
				after, expected, code := model.amend(id, accounts[id], price, quantity)
				got, want, gotCode, wantCode = result.Trades, expected, RejectCodeFor(err), code
				if code == RejectNone || code == RejectSelfTrade {
					amends++
					order := result.Order
					if order.Status != after.status || order.FilledUnits != after.filled || order.Quantity.Units() != after.quantity {
						t.Fatalf("seed %d step %d: amended order = %+v, want %+v", seed, step, order, after)
					}
					filled[id] = order.FilledUnits
				}
			default:
				id := domain.OrderID(step + 1)
				if len(model.resting) > 0 && random.IntN(30) == 0 {
					id = model.resting[random.IntN(len(model.resting))].id
				}
				spec := randomOrder(random, id)
				order := buildOracleOrder(t, symbol, spec)
				result, err := engine.Process(order, execution)
				after, expected, code := model.place(spec)
				got, want, gotCode, wantCode = result, expected, RejectCodeFor(err), code
				if order.Status() != after.status || order.FilledUnits() != after.filled || order.Quantity().Units() != after.quantity {
					t.Fatalf("seed %d step %d: order status %d filled %d quantity %d, want %+v", seed, step, order.Status(), order.FilledUnits(), order.Quantity().Units(), after)
				}
				if id == domain.OrderID(step+1) {
					ids = append(ids, id)
					accounts[id] = spec.account
					filled[id] = order.FilledUnits()
				}
			}

			seen[wantCode]++
			trades += len(got)
			if gotCode != wantCode {
				t.Fatalf("seed %d step %d: code = %q, want %q", seed, step, gotCode, wantCode)
			}
			if !slices.Equal(engineTrades(got), want) {
				t.Fatalf("seed %d step %d: trades = %v, want %v", seed, step, engineTrades(got), want)
			}
			for index, trade := range got {
				if trade.ID() != execution.FirstTradeID+domain.TradeID(index) || trade.TradeIndex() != int64(index) {
					t.Fatalf("seed %d step %d: trade ID %d index %d", seed, step, trade.ID(), trade.TradeIndex())
				}
				for _, id := range []domain.OrderID{trade.MakerOrderID(), trade.TakerOrderID()} {
					tradedUnits[id] += trade.Quantity().Units()
				}
				filled[trade.MakerOrderID()] += trade.Quantity().Units()
			}
			state := engineState(t, book)
			for i, side := range model.state() {
				if !slices.Equal(state[i], side) {
					t.Fatalf("seed %d step %d: side %d = %+v, want %+v", seed, step, i, state[i], side)
				}
				for _, order := range state[i] {
					if order.filled != tradedUnits[order.id] || order.filled != filled[order.id] || order.filled >= order.quantity {
						t.Fatalf("seed %d step %d: order %+v, traded %d", seed, step, order, tradedUnits[order.id])
					}
				}
			}
			if err := book.CheckInvariants(); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
		}
	}

	for _, code := range []RejectCode{
		RejectNone, RejectSymbolNotTrading, RejectDuplicateOrder, RejectPriceOutsideBand, RejectPostOnlyWouldTrade,
		RejectInsufficientLiquidity, RejectSelfTrade, RejectOrderNotFound, RejectQuantityBelowMinimum, RejectInvalidAmend,
	} {
		if seen[code] == 0 {
			t.Errorf("random commands never produced %q", code)
		}
	}
	t.Logf("sequences %d, trades %d, amends %d, outcomes %v", sequences, trades, amends, seen)
}

func buildOracleOrder(t *testing.T, symbol domain.Symbol, spec oracleOrder) *domain.Order {
	t.Helper()
	orderType := domain.OrderTypeLimit
	if spec.market {
		orderType = domain.OrderTypeMarket
	}
	order, err := buildOrder(orderSpec{
		id: spec.id, clientOrderID: "oracle", account: spec.account, symbol: symbol, side: spec.side,
		orderType: orderType, tif: spec.tif, price: spec.price, quantity: spec.quantity, postOnly: spec.postOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &order
}
