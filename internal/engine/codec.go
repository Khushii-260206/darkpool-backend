package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

var (
	ErrUnsupportedEventVersion = errors.New("event version is not supported")
	ErrInvalidEvent            = errors.New("event is invalid")
)

func EncodeCommand(command Command) ([]byte, error) {
	if err := command.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(command)
}

func DecodeCommand(data []byte) (Command, error) {
	var header struct {
		Version uint16 `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	if header.Version != CommandVersion {
		return Command{}, fmt.Errorf("%w: %d", ErrUnsupportedCommandVersion, header.Version)
	}
	var command Command
	if err := decodeExact(data, &command); err != nil {
		return Command{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	}
	if err := command.Validate(); err != nil {
		return Command{}, err
	}
	return command, nil
}

func EncodeEvent(event Event) ([]byte, error) {
	if err := event.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(event)
}

func DecodeEvent(data []byte) (Event, error) {
	var header struct {
		Version uint16 `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Event{}, fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	if header.Version != EventVersion {
		return Event{}, fmt.Errorf("%w: %d", ErrUnsupportedEventVersion, header.Version)
	}
	var event Event
	if err := decodeExact(data, &event); err != nil {
		return Event{}, fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	if err := event.Validate(); err != nil {
		return Event{}, err
	}
	return event, nil
}

func (e Event) Validate() error {
	if e.Version != EventVersion {
		return fmt.Errorf("%w: %d", ErrUnsupportedEventVersion, e.Version)
	}
	if e.Sequence <= 0 {
		return fmt.Errorf("%w: sequence must be positive", ErrInvalidEvent)
	}
	var expected Event
	var text []string
	count := 0
	if p := e.Accepted; p != nil {
		p.attach(&expected)
		count++
		text = []string{string(p.Command), p.ClientOrderID, p.Symbol, p.Side, p.OrderType, p.TimeInForce,
			p.ExternalRef, p.Asset, p.Status}
	}
	if p := e.Rejected; p != nil {
		p.attach(&expected)
		count++
		text = []string{string(p.Command), p.Symbol, p.ExternalRef, p.Reason}
	}
	if p := e.Trade; p != nil {
		p.attach(&expected)
		count++
		text = []string{p.Symbol, p.TakerSide}
	}
	if p := e.Canceled; p != nil {
		p.attach(&expected)
		count++
		text = []string{p.Symbol}
	}
	if p := e.BalanceChanged; p != nil {
		p.attach(&expected)
		count++
		text = []string{p.Asset}
	}
	if count != 1 || e.Type != expected.Type {
		return fmt.Errorf("%w: type %q with %d payloads", ErrInvalidEvent, e.Type, count)
	}
	for _, value := range text {
		if !utf8.ValidString(value) {
			return fmt.Errorf("%w: text is not valid UTF-8", ErrInvalidEvent)
		}
	}
	return nil
}

func decodeExact[T any](data []byte, value *T) error {
	if err := json.Unmarshal(data, value); err != nil {
		return err
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if !bytes.Equal(canonical, data) {
		return errors.New("data is not in the encoded form")
	}
	return nil
}
