package engine

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func TestStampsMustFollowOnFromTheLastCommand(t *testing.T) {
	e := emptyEngine(t)
	add := command(t, addSymbol("BTC", "USD"))
	for name, stamp := range map[string]Stamp{
		"skipped sequence": {Sequence: 2, At: testTime, FirstTradeID: 1},
		"no time":          {Sequence: 1, FirstTradeID: 1},
		"wrong trade ID":   {Sequence: 1, At: testTime, FirstTradeID: 2},
	} {
		if _, err := e.Apply(add, stamp); !errors.Is(err, ErrInvalidStamp) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	first := Stamp{Sequence: 1, At: testTime, FirstTradeID: 1}
	if _, err := e.Apply(add, first); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(add, first); !errors.Is(err, ErrInvalidStamp) {
		t.Errorf("repeated sequence: error = %v", err)
	}
}

func TestIDsAndTimesComeFromTheStamp(t *testing.T) {
	payloads := append(setUp(),
		limit(1, "sell", 100, 2),
		limit(2, "buy", 100, 1),
		limit(2, "buy", 101, 1),
	)
	run := func() []Event {
		e := emptyEngine(t)
		var events []Event
		var trades domain.TradeID
		for i, payload := range payloads {
			stamp := Stamp{Sequence: int64(i + 1), At: testTime.Add(time.Duration(i) * time.Hour), FirstTradeID: trades + 1}
			applied, err := e.Apply(command(t, payload), stamp)
			if err != nil {
				t.Fatal(err)
			}
			for _, event := range applied {
				if event.CommandSequence != stamp.Sequence || event.Time != stamp.At.UnixNano() {
					t.Fatalf("event = %+v, want stamp %+v", event, stamp)
				}
				if event.Trade != nil {
					trades = event.Trade.TradeID
					if event.Trade.MakerOrderID != 6 || event.Trade.TakerOrderID != domain.OrderID(stamp.Sequence) {
						t.Fatalf("trade = %+v", event.Trade)
					}
				}
			}
			events = append(events, applied...)
		}
		if trades != 2 {
			t.Fatalf("last trade ID = %d", trades)
		}
		return events
	}
	if first, second := run(), run(); !reflect.DeepEqual(first, second) {
		t.Error("the same stamped commands gave different events")
	}
}

func TestEnginePackagesReadNoClockOrRandomness(t *testing.T) {
	banned := map[string]bool{
		"time.Now": true, "time.Since": true, "time.Until": true,
		"domain.NewAccount": true, "domain.NewAccountWithType": true,
	}
	for _, directory := range []string{".", "../matching", "../orderbook", "../risk", "../ledger", "../account"} {
		files, err := filepath.Glob(filepath.Join(directory, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no files in %s: %v", directory, err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, imported := range parsed.Imports {
				name, _ := strconv.Unquote(imported.Path.Value)
				if strings.HasSuffix(name, "/rand") || strings.HasSuffix(name, "/rand/v2") {
					t.Errorf("%s imports %s", path, name)
				}
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok {
					if pkg, ok := selector.X.(*ast.Ident); ok && banned[pkg.Name+"."+selector.Sel.Name] {
						t.Errorf("%s uses %s.%s", path, pkg.Name, selector.Sel.Name)
					}
				}
				return true
			})
		}
	}
}
