package engine

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

const CommandVersion uint16 = 1

var (
	ErrUnsupportedCommandVersion = errors.New("command version is not supported")
	ErrInvalidCommand            = errors.New("command is invalid")
)

type CommandType string

const (
	CommandPlaceOrder      CommandType = "place_order"
	CommandCancel          CommandType = "cancel"
	CommandAmend           CommandType = "amend"
	CommandDeposit         CommandType = "deposit"
	CommandWithdraw        CommandType = "withdraw"
	CommandAddSymbol       CommandType = "add_symbol"
	CommandSetSymbolStatus CommandType = "set_symbol_status"
	CommandSetAccount      CommandType = "set_account"
)

const (
	STPCancelNewest  = "cancel_newest"
	STPCancelOldest  = "cancel_oldest"
	STPDecrementBoth = "decrement_both"
)

type Command struct {
	Version         uint16           `json:"version"`
	Type            CommandType      `json:"type"`
	PlaceOrder      *PlaceOrder      `json:"place_order,omitempty"`
	Cancel          *Cancel          `json:"cancel,omitempty"`
	Amend           *Amend           `json:"amend,omitempty"`
	Deposit         *Deposit         `json:"deposit,omitempty"`
	Withdraw        *Withdraw        `json:"withdraw,omitempty"`
	AddSymbol       *AddSymbol       `json:"add_symbol,omitempty"`
	SetSymbolStatus *SetSymbolStatus `json:"set_symbol_status,omitempty"`
	SetAccount      *SetAccount      `json:"set_account,omitempty"`
}

type Payload interface {
	wrap(*Command)
	validate() error
}

type PlaceOrder struct {
	OrderID        domain.OrderID   `json:"order_id"`
	ClientOrderID  string           `json:"client_order_id"`
	AccountID      domain.AccountID `json:"account_id"`
	Symbol         string           `json:"symbol"`
	Side           string           `json:"side"`
	OrderType      string           `json:"order_type"`
	TimeInForce    string           `json:"time_in_force"`
	Price          int64            `json:"price,omitempty"`
	MaxPrice       int64            `json:"max_price,omitempty"`
	Quantity       int64            `json:"quantity"`
	PostOnly       bool             `json:"post_only,omitempty"`
	TakerFeeBPS    int64            `json:"taker_fee_bps"`
	MakerFeeBPS    int64            `json:"maker_fee_bps"`
	ReferencePrice int64            `json:"reference_price,omitempty"`
}

type Cancel struct {
	OrderID   domain.OrderID   `json:"order_id"`
	AccountID domain.AccountID `json:"account_id"`
}

type Amend struct {
	OrderID        domain.OrderID   `json:"order_id"`
	AccountID      domain.AccountID `json:"account_id"`
	Price          int64            `json:"price"`
	Quantity       int64            `json:"quantity"`
	TakerFeeBPS    int64            `json:"taker_fee_bps"`
	MakerFeeBPS    int64            `json:"maker_fee_bps"`
	ReferencePrice int64            `json:"reference_price,omitempty"`
}

type Deposit struct {
	ExternalRef string           `json:"external_ref"`
	AccountID   domain.AccountID `json:"account_id"`
	Asset       string           `json:"asset"`
	Units       int64            `json:"units"`
}

type Withdraw struct {
	ExternalRef string           `json:"external_ref"`
	AccountID   domain.AccountID `json:"account_id"`
	Asset       string           `json:"asset"`
	Units       int64            `json:"units"`
}

type AssetSpec struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Precision uint8  `json:"precision"`
}

type AddSymbol struct {
	Base                AssetSpec `json:"base"`
	Quote               AssetSpec `json:"quote"`
	TickSize            uint64    `json:"tick_size"`
	LotSize             uint64    `json:"lot_size"`
	MinQuantity         uint64    `json:"min_quantity"`
	MaxQuantity         uint64    `json:"max_quantity"`
	PriceBandBPS        uint32    `json:"price_band_bps,omitempty"`
	Status              string    `json:"status"`
	SelfTradePrevention string    `json:"self_trade_prevention"`
}

type SetSymbolStatus struct {
	Symbol string `json:"symbol"`
	Status string `json:"status"`
}

type SetAccount struct {
	AccountID domain.AccountID     `json:"account_id"`
	Status    domain.AccountStatus `json:"status"`
}

func NewCommand(payload Payload) (Command, error) {
	if payload == nil {
		return Command{}, ErrInvalidCommand
	}
	command := Command{Version: CommandVersion}
	payload.wrap(&command)
	if err := command.Validate(); err != nil {
		return Command{}, err
	}
	return command, nil
}

func (c Command) Validate() error {
	if c.Version != CommandVersion {
		return fmt.Errorf("%w: %d", ErrUnsupportedCommandVersion, c.Version)
	}
	payload, count := c.payload()
	if count != 1 {
		return fmt.Errorf("%w: %d payloads", ErrInvalidCommand, count)
	}
	var expected Command
	payload.wrap(&expected)
	if c.Type != expected.Type {
		return fmt.Errorf("%w: type %q carries a %q payload", ErrInvalidCommand, c.Type, expected.Type)
	}
	if err := payload.validate(); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrInvalidCommand, c.Type, err)
	}
	return nil
}

func (c Command) payload() (Payload, int) {
	var found Payload
	count := 0
	add := func(present bool, payload Payload) {
		if present {
			found = payload
			count++
		}
	}
	add(c.PlaceOrder != nil, c.PlaceOrder)
	add(c.Cancel != nil, c.Cancel)
	add(c.Amend != nil, c.Amend)
	add(c.Deposit != nil, c.Deposit)
	add(c.Withdraw != nil, c.Withdraw)
	add(c.AddSymbol != nil, c.AddSymbol)
	add(c.SetSymbolStatus != nil, c.SetSymbolStatus)
	add(c.SetAccount != nil, c.SetAccount)
	return found, count
}

func (p *PlaceOrder) wrap(c *Command)      { c.Type, c.PlaceOrder = CommandPlaceOrder, p }
func (p *Cancel) wrap(c *Command)          { c.Type, c.Cancel = CommandCancel, p }
func (p *Amend) wrap(c *Command)           { c.Type, c.Amend = CommandAmend, p }
func (p *Deposit) wrap(c *Command)         { c.Type, c.Deposit = CommandDeposit, p }
func (p *Withdraw) wrap(c *Command)        { c.Type, c.Withdraw = CommandWithdraw, p }
func (p *AddSymbol) wrap(c *Command)       { c.Type, c.AddSymbol = CommandAddSymbol, p }
func (p *SetSymbolStatus) wrap(c *Command) { c.Type, c.SetSymbolStatus = CommandSetSymbolStatus, p }

func (p *SetAccount) wrap(c *Command) { c.Type, c.SetAccount = CommandSetAccount, p }

func (p *SetAccount) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	var statusErr error
	if !p.Status.IsValid() {
		statusErr = fmt.Errorf("%w: %q", domain.ErrInvalidAccountStatus, p.Status)
	}
	return errors.Join(positive("account ID", p.AccountID), statusErr)
}

func (p *PlaceOrder) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	_, sideErr := domain.ParseOrderSide(p.Side)
	_, typeErr := domain.ParseOrderType(p.OrderType)
	_, tifErr := domain.ParseTimeInForce(p.TimeInForce)
	return errors.Join(
		checkOrder(p.OrderID, p.AccountID),
		required("client order ID", p.ClientOrderID),
		required("symbol", p.Symbol),
		sideErr, typeErr, tifErr,
		positive("quantity", p.Quantity),
		notNegative("price", p.Price),
		notNegative("max price", p.MaxPrice),
		notNegative("taker fee", p.TakerFeeBPS),
		notNegative("maker fee", p.MakerFeeBPS),
		notNegative("reference price", p.ReferencePrice),
	)
}

func (p *Cancel) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	return checkOrder(p.OrderID, p.AccountID)
}

func (p *Amend) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	return errors.Join(
		checkOrder(p.OrderID, p.AccountID),
		positive("price", p.Price),
		positive("quantity", p.Quantity),
		notNegative("taker fee", p.TakerFeeBPS),
		notNegative("maker fee", p.MakerFeeBPS),
		notNegative("reference price", p.ReferencePrice),
	)
}

func (p *Deposit) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	return checkTransfer(p.ExternalRef, p.AccountID, p.Asset, p.Units)
}

func (p *Withdraw) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	return checkTransfer(p.ExternalRef, p.AccountID, p.Asset, p.Units)
}

func (p *AddSymbol) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	_, statusErr := domain.ParseSymbolStatus(p.Status)
	var stpErr error
	switch p.SelfTradePrevention {
	case STPCancelNewest, STPCancelOldest, STPDecrementBoth:
	default:
		stpErr = fmt.Errorf("unknown self-trade prevention %q", p.SelfTradePrevention)
	}
	return errors.Join(
		required("base asset", p.Base.Code),
		required("base asset name", p.Base.Name),
		required("quote asset", p.Quote.Code),
		required("quote asset name", p.Quote.Name),
		positive("tick size", p.TickSize),
		positive("lot size", p.LotSize),
		positive("minimum quantity", p.MinQuantity),
		positive("maximum quantity", p.MaxQuantity),
		statusErr, stpErr,
	)
}

func (p *SetSymbolStatus) validate() error {
	if p == nil {
		return errors.New("payload is nil")
	}
	_, statusErr := domain.ParseSymbolStatus(p.Status)
	return errors.Join(required("symbol", p.Symbol), statusErr)
}

func checkOrder(orderID domain.OrderID, accountID domain.AccountID) error {
	return errors.Join(positive("order ID", orderID), positive("account ID", accountID))
}

func checkTransfer(ref string, accountID domain.AccountID, asset string, units int64) error {
	_, refErr := domain.NormalizeExternalRef(ref)
	return errors.Join(
		refErr,
		required("external ref", ref),
		positive("account ID", accountID),
		required("asset", asset),
		positive("units", units),
	)
}

func required(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if !utf8.ValidString(value) {
		return fmt.Errorf("%s is not valid UTF-8", field)
	}
	return nil
}

func positive[T ~int64 | ~uint64](field string, value T) error {
	if value <= 0 {
		return fmt.Errorf("%s must be positive", field)
	}
	return nil
}

func notNegative(field string, value int64) error {
	if value < 0 {
		return fmt.Errorf("%s cannot be negative", field)
	}
	return nil
}
