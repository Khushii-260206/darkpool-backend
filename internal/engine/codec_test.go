package engine

import (
	"bytes"
	"errors"
	"flag"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func goldenCommands() map[CommandType]Payload {
	return map[CommandType]Payload{
		CommandPlaceOrder: &PlaceOrder{
			ClientOrderID: "c-1", AccountID: 2, Symbol: "BTC-USD",
			Side: "buy", OrderType: "limit", TimeInForce: "gtc", Price: 100, MaxPrice: 110, Quantity: 5,
			PostOnly: true, TakerFeeBPS: 10, MakerFeeBPS: 5, ReferencePrice: 101,
		},
		CommandCancel: &Cancel{OrderID: 1, AccountID: 2},
		CommandAmend: &Amend{
			OrderID: 1, AccountID: 2, Price: 100, Quantity: 3, TakerFeeBPS: 10, MakerFeeBPS: 5, ReferencePrice: 101,
		},
		CommandDeposit:  &Deposit{ExternalRef: "dep-1", AccountID: 2, Asset: "USD", Units: math.MaxInt64},
		CommandWithdraw: &Withdraw{ExternalRef: "wd-1", AccountID: 2, Asset: "USD", Units: 1},
		CommandAddSymbol: &AddSymbol{
			Base: AssetSpec{"BTC", "Bitcoin", 8}, Quote: AssetSpec{"USD", "US Dollar", 2},
			TickSize: 100, LotSize: 1_000_000, MinQuantity: 1_000_000, MaxQuantity: math.MaxUint64,
			PriceBandBPS: 500, Status: "trading", SelfTradePrevention: STPDecrementBoth,
		},
		CommandSetSymbolStatus: &SetSymbolStatus{Symbol: "BTC-USD", Status: "halted"},
		CommandSetAccount:      &SetAccount{AccountID: 2, Status: domain.AccountStatusSuspended},
	}
}

func goldenEvents() map[EventType]EventPayload {
	return map[EventType]EventPayload{
		EventAccepted: &Accepted{
			Command: CommandPlaceOrder, OrderID: 1, ClientOrderID: "c-1", AccountID: 2, Symbol: "BTC-USD",
			Side: "buy", OrderType: "limit", TimeInForce: "gtc", Price: 100, MaxPrice: 110, Quantity: 5,
			PostOnly: true, ExternalRef: "dep-1", Asset: "USD", Units: 7, Status: "trading", Duplicate: true,
		},
		EventRejected: &Rejected{
			Command: CommandWithdraw, OrderID: 1, AccountID: 2, Symbol: "BTC-USD",
			ExternalRef: "wd-1", Reason: "INSUFFICIENT_FUNDS",
		},
		EventTrade: &Trade{
			TradeID: 1, Symbol: "BTC-USD", MakerOrderID: 2, MakerAccountID: 3, TakerOrderID: 4,
			TakerAccountID: 5, TakerSide: "sell", Price: 100, Quantity: 5, TakerFee: 2, MakerFee: 1,
		},
		EventCanceled:       &Canceled{OrderID: 1, AccountID: 2, Symbol: "BTC-USD", Quantity: 3, Remaining: 2},
		EventBalanceChanged: &BalanceChanged{AccountID: 2, Asset: "USD", Available: math.MaxInt64, Held: 1},
	}
}

func assertGolden(t *testing.T, name string, encoded []byte) []byte {
	t.Helper()
	path := filepath.Join("testdata", name+".json")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(bytes.Clone(encoded), '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	golden = bytes.TrimSuffix(golden, []byte("\n"))
	if !bytes.Equal(encoded, golden) {
		t.Fatalf("encoding changed\n got: %s\nwant: %s", encoded, golden)
	}
	return golden
}

func assertEveryFieldSet(t *testing.T, payload any) {
	t.Helper()
	value := reflect.ValueOf(payload).Elem()
	for i := range value.NumField() {
		if value.Field(i).IsZero() {
			t.Errorf("golden sample leaves %s.%s empty", value.Type().Name(), value.Type().Field(i).Name)
		}
	}
}

func TestCommandsMatchGoldenFiles(t *testing.T) {
	for commandType, payload := range goldenCommands() {
		t.Run(string(commandType), func(t *testing.T) {
			assertEveryFieldSet(t, payload)
			command, err := NewCommand(payload)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := EncodeCommand(command)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodeCommand(assertGolden(t, "command_"+string(commandType), encoded))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, command) {
				t.Fatalf("decoded = %+v, want %+v", decoded, command)
			}
		})
	}
}

func TestEventsMatchGoldenFiles(t *testing.T) {
	for eventType, payload := range goldenEvents() {
		t.Run(string(eventType), func(t *testing.T) {
			assertEveryFieldSet(t, payload)
			event := Event{Version: EventVersion, Sequence: 9, CommandSequence: 4, Time: testTime.UnixNano()}
			payload.attach(&event)
			encoded, err := EncodeEvent(event)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodeEvent(assertGolden(t, "event_"+string(eventType), encoded))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, event) {
				t.Fatalf("decoded = %+v, want %+v", decoded, event)
			}
		})
	}
}

func TestDecodeRejectsAnythingButTheEncodedForm(t *testing.T) {
	valid := `{"version":1,"type":"cancel","cancel":{"order_id":1,"account_id":2}}`
	if _, err := DecodeCommand([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, data string
		err        error
	}{
		{"empty", "", ErrInvalidCommand},
		{"cut short", valid[:len(valid)-1], ErrInvalidCommand},
		{"trailing data", valid + "{}", ErrInvalidCommand},
		{"extra space", " " + valid, ErrInvalidCommand},
		{"unknown field", strings.Replace(valid, "}}", `,"x":1}}`, 1), ErrInvalidCommand},
		{"repeated field", strings.Replace(valid, "}}", `,"account_id":3}}`, 1), ErrInvalidCommand},
		{"wrong case", strings.Replace(valid, "order_id", "ORDER_ID", 1), ErrInvalidCommand},
		{"invalid payload", strings.Replace(valid, `"order_id":1`, `"order_id":0`, 1), ErrInvalidCommand},
		{"newer version", `{"version":2,"type":"new_thing"}`, ErrUnsupportedCommandVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodeCommand([]byte(tt.data)); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}

	event := `{"version":1,"sequence":1,"type":"canceled","canceled":{"order_id":1,"account_id":2,"symbol":"A-B","quantity":1,"remaining":0}}`
	if _, err := DecodeEvent([]byte(event)); err != nil {
		t.Fatal(err)
	}
	for data, want := range map[string]error{
		event + " ": ErrInvalidEvent,
		strings.Replace(event, `"sequence":1`, `"sequence":0`, 1):        ErrInvalidEvent,
		strings.Replace(event, `"type":"canceled"`, `"type":"trade"`, 1): ErrInvalidEvent,
		strings.Replace(event, `"version":1`, `"version":2`, 1):          ErrUnsupportedEventVersion,
		`{"version":1,"sequence":1,"type":"canceled"}`:                   ErrInvalidEvent,
	} {
		if _, err := DecodeEvent([]byte(data)); !errors.Is(err, want) {
			t.Errorf("DecodeEvent(%s) error = %v, want %v", data, err, want)
		}
	}
}

func TestInvalidTextIsNotEncoded(t *testing.T) {
	bad := "a\xffb"
	if _, err := NewCommand(&Deposit{ExternalRef: bad, AccountID: 1, Asset: "USD", Units: 1}); !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("command error = %v", err)
	}
	event := Event{Version: EventVersion, Sequence: 1}
	(&Rejected{Command: CommandDeposit, ExternalRef: bad, Reason: "X"}).attach(&event)
	if _, err := EncodeEvent(event); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("event error = %v", err)
	}
}
