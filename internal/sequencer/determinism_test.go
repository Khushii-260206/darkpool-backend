package sequencer

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type streamCommand struct {
	kind     int
	id       domain.OrderID
	account  domain.AccountID
	side     domain.OrderSide
	market   bool
	tif      domain.TimeInForce
	postOnly bool
	price    int64
	quantity int64
	halted   bool
}

const (
	streamPlace = iota
	streamCancel
	streamAmend
	streamStatus
)

func commandStream(seed uint64, length int) []streamCommand {
	random := rand.New(rand.NewPCG(seed, 48))
	commands := make([]streamCommand, 0, length)
	halted := false
	for i := range length {
		command := streamCommand{
			id:       domain.OrderID(i + 1),
			account:  domain.AccountID(1 + random.IntN(4)),
			side:     domain.OrderSide(1 + random.IntN(2)),
			tif:      domain.TimeInForceGTC,
			price:    int64(97 + random.IntN(7)),
			quantity: int64(1 + random.IntN(20)),
		}
		switch action := random.IntN(20); {
		case halted && action < 8 || action == 0:
			halted = !halted
			command.kind, command.halted = streamStatus, halted
		case action < 4 && i > 0:
			command.kind, command.id = streamCancel, domain.OrderID(1+random.IntN(i))
		case action < 8 && i > 0:
			command.kind, command.id = streamAmend, domain.OrderID(1+random.IntN(i))
		case action == 8:
			command.market, command.tif = true, domain.TimeInForceIOC
		case action == 9:
			command.tif = domain.TimeInForceIOC
		case action == 10:
			command.tif = domain.TimeInForceFOK
		case action == 11:
			command.postOnly = true
		}
		commands = append(commands, command)
	}
	return commands
}

func replay(t *testing.T, mode matching.SelfTradePrevention, commands []streamCommand) []string {
	t.Helper()
	base, err := domain.NewAsset("BTC", "Bitcoin", 0)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := domain.NewAsset("USD", "US Dollar", 2)
	if err != nil {
		t.Fatal(err)
	}
	symbol, err := domain.NewSymbolWithConfig("BTC-USD", base, quote, 1, 1, domain.SymbolConfig{
		MinQuantity: 1, MaxQuantity: 1000, PriceBandBPS: 200, Status: domain.SymbolStatusTrading,
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(symbol)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := matching.NewEngine(book, matching.WithSelfTradePrevention(mode))
	if err != nil {
		t.Fatal(err)
	}
	worker, err := matching.NewWorker(engine, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = worker.Close() }()
	sequencer, err := New(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := domain.NewPrice(symbol, 100)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	accounts := map[domain.OrderID]domain.AccountID{}
	transcript := []string{}
	record := func(format string, args ...any) {
		transcript = append(transcript, fmt.Sprintf(format, args...))
	}
	for i, command := range commands {
		executedAt := testTime.Add(time.Duration(i) * time.Millisecond)
		switch command.kind {
		case streamStatus:
			status := domain.SymbolStatusTrading
			if command.halted {
				status = domain.SymbolStatusHalted
			}
			sequence, err := sequencer.SetSymbolStatus(ctx, worker, status)
			record("%d status %d %v", sequence, status, err)
		case streamCancel:
			snapshot, sequence, err := sequencer.Cancel(ctx, worker, command.id, accounts[command.id])
			record("%d cancel %+v %v", sequence, snapshot, err)
		case streamAmend:
			price, err := domain.NewPrice(symbol, command.price)
			if err != nil {
				t.Fatal(err)
			}
			quantity, err := domain.NewQuantity(symbol, command.quantity)
			if err != nil {
				t.Fatal(err)
			}
			amendment := matching.Amendment{OrderID: command.id, AccountID: accounts[command.id], Price: price, Quantity: quantity}
			result, sequence, err := sequencer.Amend(ctx, worker, amendment, executedAt, 1, 2, &reference)
			record("%d amend %+v %v", sequence, result, err)
		default:
			quantity, err := domain.NewQuantity(symbol, command.quantity)
			if err != nil {
				t.Fatal(err)
			}
			orderType, price := domain.OrderTypeLimit, (*domain.Price)(nil)
			if command.market {
				orderType = domain.OrderTypeMarket
			} else {
				value, err := domain.NewPrice(symbol, command.price)
				if err != nil {
					t.Fatal(err)
				}
				price = &value
			}
			order, err := domain.NewOrder(command.id, "stream", command.account, symbol, command.side,
				orderType, command.tif, price, quantity, command.postOnly, int64(i+1), executedAt)
			if err != nil {
				t.Fatal(err)
			}
			accounts[command.id] = command.account
			trades, err := sequencer.ExecuteWithReferencePrice(ctx, worker, &order, executedAt, 1, 2, &reference)
			record("%d place %d %d %d %+v %v", sequencer.LastSequence(), order.ID(), order.Status(), order.FilledUnits(), trades, err)
		}
		if err := worker.CheckInvariants(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
	for _, side := range []domain.OrderSide{domain.OrderSideSell, domain.OrderSideBuy} {
		snapshots, err := book.OpposingOrderSnapshots(side)
		if err != nil {
			t.Fatal(err)
		}
		record("book %d %+v", side, snapshots)
	}
	record("last sequence %d trade ID %d", sequencer.LastSequence(), sequencer.LastTradeID())
	return transcript
}

func compareTranscripts(t *testing.T, want, got []string) {
	t.Helper()
	if slices.Equal(want, got) {
		return
	}
	for i := range min(len(want), len(got)) {
		if want[i] != got[i] {
			t.Fatalf("line %d differs:\n%s\n%s", i, want[i], got[i])
		}
	}
	t.Fatalf("lengths differ: %d and %d", len(want), len(got))
}

func TestSameCommandStreamGivesSameResult(t *testing.T) {
	for _, mode := range []matching.SelfTradePrevention{matching.SelfTradeCancelNewest, matching.SelfTradeCancelOldest, matching.SelfTradeDecrementBoth} {
		for seed := range uint64(8) {
			commands := commandStream(seed, 500)
			want := replay(t, mode, commands)
			for range 3 {
				compareTranscripts(t, want, replay(t, mode, commands))
			}
		}
	}
}

func TestConcurrentReplaysDoNotAffectEachOther(t *testing.T) {
	commands := commandStream(1, 1000)
	want := replay(t, matching.SelfTradeCancelNewest, commands)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if !slices.Equal(want, replay(t, matching.SelfTradeCancelNewest, commands)) {
				t.Error("concurrent replay differs")
			}
		})
	}
	group.Wait()
}

func TestEngineHasNoHiddenInputs(t *testing.T) {
	for _, directory := range []string{".", "../matching", "../orderbook"} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(directory, name)
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range file.Imports {
				if strings.Contains(spec.Path.Value, "rand") {
					t.Errorf("%s imports %s", path, spec.Path.Value)
				}
			}
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "time" && slices.Contains([]string{"Now", "Since", "Until"}, selector.Sel.Name) {
					t.Errorf("%s reads the clock with time.%s", path, selector.Sel.Name)
				}
				return true
			})
		}
	}
}
