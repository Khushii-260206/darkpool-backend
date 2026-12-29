package engine

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func emptyEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(Config{
		FeeAccount:   newAccount(t, 900, domain.AccountTypeFee),
		WorldAccount: newAccount(t, 901, domain.AccountTypeWorld),
		MaxFeeBPS:    maxFeeBPS,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func counting() StampFunc {
	var sequence int64
	return func(lastTradeID domain.TradeID) Stamp {
		sequence++
		return Stamp{Sequence: sequence, At: testTime, FirstTradeID: lastTradeID + 1}
	}
}

func startLoop(t *testing.T, capacity int, stamp StampFunc) *Loop {
	t.Helper()
	loop, err := NewLoop(emptyEngine(t), capacity, stamp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(loop.Close)
	return loop
}

func command(t *testing.T, payload Payload) Command {
	t.Helper()
	built, err := NewCommand(payload)
	if err != nil {
		t.Fatal(err)
	}
	return built
}

func addSymbol(base, quote string) *AddSymbol {
	return &AddSymbol{
		Base: AssetSpec{base, base, 0}, Quote: AssetSpec{quote, quote, 0},
		TickSize: 1, LotSize: 1, MinQuantity: 1, MaxQuantity: 1_000_000,
		Status: "trading", SelfTradePrevention: STPCancelNewest,
	}
}

func limit(id domain.OrderID, account domain.AccountID, side string, price, units int64) *PlaceOrder {
	return &PlaceOrder{
		OrderID: id, ClientOrderID: "c", AccountID: account, Symbol: "BTC-USD",
		Side: side, OrderType: "limit", TimeInForce: "gtc", Price: price, Quantity: units,
	}
}

func setUp() []Payload {
	return []Payload{
		addSymbol("BTC", "USD"),
		&SetAccount{AccountID: 1, Status: domain.AccountStatusActive},
		&SetAccount{AccountID: 2, Status: domain.AccountStatusActive},
		&Deposit{ExternalRef: "d1", AccountID: 1, Asset: "BTC", Units: 10},
		&Deposit{ExternalRef: "d2", AccountID: 2, Asset: "USD", Units: 2_000},
	}
}

func TestLoopRunsAMarketFromCommandsAlone(t *testing.T) {
	loop := startLoop(t, 1, counting())
	payloads := append(setUp(),
		limit(1, 1, "sell", 100, 4),
		limit(2, 2, "buy", 100, 1),
		limit(3, 2, "buy", 100, 1),
		&Amend{OrderID: 1, AccountID: 1, Price: 101, Quantity: 5},
		&Cancel{OrderID: 1, AccountID: 1},
		&Withdraw{ExternalRef: "w1", AccountID: 2, Asset: "BTC", Units: 2},
		&SetSymbolStatus{Symbol: "BTC-USD", Status: "halted"},
		&SetAccount{AccountID: 1, Status: domain.AccountStatusSuspended},
		&SetAccount{AccountID: 1, Status: domain.AccountStatusSuspended},
	)
	var trades []domain.TradeID
	var events int64
	for i, payload := range payloads {
		result, err := loop.Submit(context.Background(), command(t, payload))
		if err != nil {
			t.Fatalf("command %d: %v", i+1, err)
		}
		if result.Sequence != int64(i+1) || len(result.Events) == 0 {
			t.Fatalf("command %d: result = %+v", i+1, result)
		}
		for _, event := range result.Events {
			events++
			if event.Sequence != events {
				t.Fatalf("event sequence = %d, want %d", event.Sequence, events)
			}
			if event.Trade != nil {
				trades = append(trades, event.Trade.TradeID)
			}
		}
	}
	if len(trades) != 2 || trades[0] != 1 || trades[1] != 2 {
		t.Errorf("trade IDs = %v", trades)
	}
}

func TestLoopReportsWhyACommandWasRejected(t *testing.T) {
	loop := startLoop(t, 4, counting())
	for _, payload := range append(setUp(), &SetAccount{AccountID: 3, Status: domain.AccountStatusClosed}) {
		if _, err := loop.Submit(context.Background(), command(t, payload)); err != nil {
			t.Fatal(err)
		}
	}
	finerUSD := addSymbol("ETH", "USD")
	finerUSD.Quote.Precision = 2
	badTick := addSymbol("ETH", "BTC")
	badTick.MinQuantity, badTick.LotSize = 3, 2
	unknownSymbol := limit(9, 1, "sell", 100, 1)
	unknownSymbol.Symbol = "ETH-USD"
	marketWithPrice := limit(9, 1, "sell", 100, 1)
	marketWithPrice.OrderType, marketWithPrice.TimeInForce = "market", "ioc"
	highFee := limit(9, 1, "sell", 100, 1)
	highFee.TakerFeeBPS = maxFeeBPS + 1

	tests := []struct {
		name    string
		payload Payload
		reason  string
	}{
		{"same symbol", addSymbol("BTC", "USD"), "DUPLICATE_SYMBOL"},
		{"asset redefined", finerUSD, "ASSET_CONFLICT"},
		{"bad symbol", badTick, "INVALID_SYMBOL"},
		{"unknown symbol", unknownSymbol, "SYMBOL_MISMATCH"},
		{"unknown asset", &Deposit{ExternalRef: "d3", AccountID: 1, Asset: "DOGE", Units: 1}, "UNKNOWN_ASSET"},
		{"overdraft", &Withdraw{ExternalRef: "w9", AccountID: 1, Asset: "BTC", Units: 11}, "INSUFFICIENT_FUNDS"},
		{"market with price", marketWithPrice, "PRICE_NOT_ALLOWED"},
		{"high fee", highFee, "FEE_ABOVE_RESERVE"},
		{"amend unknown", &Amend{OrderID: 9, AccountID: 1, Price: 1, Quantity: 1}, "ORDER_NOT_FOUND"},
		{"cancel unknown", &Cancel{OrderID: 9, AccountID: 1}, "ORDER_NOT_FOUND"},
		{"status of unknown", &SetSymbolStatus{Symbol: "ETH-USD", Status: "halted"}, "SYMBOL_MISMATCH"},
		{"reopen closed", &SetAccount{AccountID: 3, Status: domain.AccountStatusActive}, "ACCOUNT_CLOSED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := loop.Submit(context.Background(), command(t, tt.payload))
			if err == nil {
				t.Fatal("command was accepted")
			}
			if len(result.Events) != 1 || result.Events[0].Rejected == nil || result.Events[0].Rejected.Reason != tt.reason {
				t.Fatalf("events = %+v, err = %v", result.Events, err)
			}
		})
	}
}

func TestLoopSerializesConcurrentCommands(t *testing.T) {
	loop := startLoop(t, 2, counting())
	for _, payload := range setUp() {
		if _, err := loop.Submit(context.Background(), command(t, payload)); err != nil {
			t.Fatal(err)
		}
	}

	const submitters = 50
	results := make(chan Result, submitters)
	var group sync.WaitGroup
	for i := range submitters {
		side, account := "buy", domain.AccountID(2)
		if i%2 == 0 {
			side, account = "sell", 1
		}
		placed := command(t, limit(domain.OrderID(i+1), account, side, 10, 1))
		if account == 1 {
			placed.PlaceOrder.Quantity = 1
			if i >= 20 {
				placed = command(t, &Cancel{OrderID: domain.OrderID(i + 1), AccountID: 1})
			}
		}
		group.Go(func() {
			result, _ := loop.Submit(context.Background(), placed)
			results <- result
		})
	}
	group.Wait()
	close(results)

	seen := map[int64]bool{}
	for result := range results {
		if result.Sequence <= 5 || result.Sequence > 5+submitters || seen[result.Sequence] {
			t.Fatalf("sequence %d is out of range or repeated", result.Sequence)
		}
		seen[result.Sequence] = true
	}
}

func TestLoopQueueIsBounded(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	stamp := counting()
	loop := startLoop(t, 1, func(last domain.TradeID) Stamp {
		entered <- struct{}{}
		<-release
		return stamp(last)
	})
	add := command(t, addSymbol("BTC", "USD"))

	submit := func(ctx context.Context) <-chan error {
		result := make(chan error, 1)
		go func() {
			_, err := loop.Submit(ctx, add)
			result <- err
		}()
		return result
	}
	first := submit(context.Background())
	<-entered

	queued, cancel := context.WithCancel(context.Background())
	second := submit(queued)
	for len(loop.queue) != 1 {
		time.Sleep(time.Millisecond)
	}

	full, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	if _, err := loop.Submit(full, add); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("full queue error = %v", err)
	}

	cancel()
	release <- struct{}{}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; !errors.Is(err, context.Canceled) {
		t.Fatalf("queued command error = %v", err)
	}
}

func TestLoopKeepsItsOwnCopyOfACommand(t *testing.T) {
	release := make(chan struct{})
	stamp := counting()
	loop := startLoop(t, 1, func(last domain.TradeID) Stamp {
		<-release
		return stamp(last)
	})
	payload := addSymbol("BTC", "USD")
	add := command(t, payload)
	done := make(chan Result)
	go func() {
		result, _ := loop.Submit(context.Background(), add)
		done <- result
	}()
	release <- struct{}{}
	payload.Base.Code = "ETH"
	if result := <-done; result.Events[0].Accepted.Symbol != "BTC-USD" {
		t.Errorf("events = %+v", result.Events)
	}
}

func TestLoopClosesAndHalts(t *testing.T) {
	loop := startLoop(t, 1, counting())
	loop.Close()
	loop.Close()
	add := command(t, addSymbol("BTC", "USD"))
	if _, err := loop.Submit(context.Background(), add); !errors.Is(err, ErrLoopClosed) {
		t.Errorf("closed error = %v", err)
	}

	broken := startLoop(t, 1, func(domain.TradeID) Stamp { panic("boom") })
	for range 2 {
		if _, err := broken.Submit(context.Background(), add); !errors.Is(err, ErrLoopHalted) {
			t.Errorf("halted error = %v", err)
		}
	}
}

func TestLoopAndApplyRejectBadInput(t *testing.T) {
	if _, err := NewLoop(nil, 1, counting()); !errors.Is(err, ErrInvalidLoop) {
		t.Errorf("NewLoop() error = %v", err)
	}
	if _, err := emptyEngine(t).Apply(command(t, addSymbol("BTC", "USD")), Stamp{}); !errors.Is(err, ErrInvalidStamp) {
		t.Errorf("Apply() error = %v", err)
	}
	loop := startLoop(t, 1, counting())
	if _, err := loop.Submit(context.Background(), Command{}); !errors.Is(err, ErrUnsupportedCommandVersion) {
		t.Errorf("Submit() error = %v", err)
	}
}
