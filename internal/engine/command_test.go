package engine

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

func samplePayloads() map[CommandType]Payload {
	return map[CommandType]Payload{
		CommandPlaceOrder: &PlaceOrder{
			OrderID: math.MaxInt64, ClientOrderID: "c-1", AccountID: 2, Symbol: "BTC-USD",
			Side: "buy", OrderType: "market", TimeInForce: "ioc", MaxPrice: 110, Quantity: 5,
			TakerFeeBPS: 10, MakerFeeBPS: 5, ReferencePrice: 100,
		},
		CommandCancel: &Cancel{OrderID: 1, AccountID: 2},
		CommandAmend: &Amend{
			OrderID: 1, AccountID: 2, Price: 100, Quantity: 3, TakerFeeBPS: 10, MakerFeeBPS: 5, ReferencePrice: 100,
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

func TestEveryCommandSurvivesSerialization(t *testing.T) {
	for commandType, payload := range samplePayloads() {
		t.Run(string(commandType), func(t *testing.T) {
			command, err := NewCommand(payload)
			if err != nil {
				t.Fatal(err)
			}
			if command.Type != commandType || command.Version != CommandVersion {
				t.Fatalf("command = %+v", command)
			}
			data, err := json.Marshal(command)
			if err != nil {
				t.Fatal(err)
			}
			var decoded Command
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, command) {
				t.Fatalf("decoded = %+v, want %+v", decoded, command)
			}
			if err := decoded.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEveryCommandFieldIsSerialized(t *testing.T) {
	types := []reflect.Type{reflect.TypeFor[Command](), reflect.TypeFor[AssetSpec]()}
	for _, payload := range samplePayloads() {
		types = append(types, reflect.TypeOf(payload).Elem())
	}
	for _, structType := range types {
		for i := range structType.NumField() {
			field := structType.Field(i)
			if !field.IsExported() || field.Tag.Get("json") == "" || field.Tag.Get("json") == "-" {
				t.Errorf("%s.%s is not serialized", structType.Name(), field.Name)
			}
		}
	}
}

func TestCommandValidation(t *testing.T) {
	cancel := &Cancel{OrderID: 1, AccountID: 2}
	tests := []struct {
		name    string
		command Command
		err     error
	}{
		{"unknown version", Command{Version: 2, Type: CommandCancel, Cancel: cancel}, ErrUnsupportedCommandVersion},
		{"no version", Command{Type: CommandCancel, Cancel: cancel}, ErrUnsupportedCommandVersion},
		{"no payload", Command{Version: 1, Type: CommandCancel}, ErrInvalidCommand},
		{"wrong type", Command{Version: 1, Type: CommandAmend, Cancel: cancel}, ErrInvalidCommand},
		{"two payloads", Command{Version: 1, Type: CommandCancel, Cancel: cancel, Deposit: &Deposit{}}, ErrInvalidCommand},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.command.Validate(); !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
		})
	}
	if _, err := NewCommand(nil); !errors.Is(err, ErrInvalidCommand) {
		t.Errorf("nil payload error = %v", err)
	}
}

func TestMalformedPayloadsAreRejected(t *testing.T) {
	bad := map[string]Payload{
		"nil place":         (*PlaceOrder)(nil),
		"nil cancel":        (*Cancel)(nil),
		"nil amend":         (*Amend)(nil),
		"nil deposit":       (*Deposit)(nil),
		"nil withdraw":      (*Withdraw)(nil),
		"nil symbol":        (*AddSymbol)(nil),
		"nil status":        (*SetSymbolStatus)(nil),
		"nil account":       (*SetAccount)(nil),
		"empty account":     &SetAccount{},
		"unknown status":    &SetAccount{AccountID: 1, Status: "frozen"},
		"empty place":       &PlaceOrder{},
		"empty cancel":      &Cancel{},
		"empty amend":       &Amend{},
		"empty deposit":     &Deposit{},
		"empty withdraw":    &Withdraw{},
		"empty symbol":      &AddSymbol{},
		"empty status":      &SetSymbolStatus{},
		"negative price":    &PlaceOrder{OrderID: 1, ClientOrderID: "c", AccountID: 1, Symbol: "A-B", Side: "buy", OrderType: "limit", TimeInForce: "gtc", Price: -1, Quantity: 1},
		"unknown side":      &PlaceOrder{OrderID: 1, ClientOrderID: "c", AccountID: 1, Symbol: "A-B", Side: "up", OrderType: "limit", TimeInForce: "gtc", Price: 1, Quantity: 1},
		"negative transfer": &Deposit{ExternalRef: "r", AccountID: 1, Asset: "USD", Units: -1},
	}
	for name, payload := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := NewCommand(payload); !errors.Is(err, ErrInvalidCommand) {
				t.Errorf("error = %v", err)
			}
		})
	}
}
