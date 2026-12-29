package engine

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

const EventVersion uint16 = 1

type EventType string

const (
	EventAccepted       EventType = "accepted"
	EventRejected       EventType = "rejected"
	EventTrade          EventType = "trade"
	EventCanceled       EventType = "canceled"
	EventBalanceChanged EventType = "balance_changed"
)

const (
	RejectExternalRefConflict = "EXTERNAL_REF_CONFLICT"
	RejectDuplicateSymbol     = "DUPLICATE_SYMBOL"
	RejectAccountSuspended    = "ACCOUNT_NOT_ACTIVE"
	RejectFeeAboveReserve     = "FEE_ABOVE_RESERVE"
	RejectUnknownAsset        = "UNKNOWN_ASSET"
	RejectAssetConflict       = "ASSET_CONFLICT"
	RejectAccountClosed       = "ACCOUNT_CLOSED"
)

type Event struct {
	Version         uint16          `json:"version"`
	Sequence        int64           `json:"sequence"`
	CommandSequence int64           `json:"command_sequence,omitempty"`
	Time            int64           `json:"time,omitempty"`
	Type            EventType       `json:"type"`
	Accepted        *Accepted       `json:"accepted,omitempty"`
	Rejected        *Rejected       `json:"rejected,omitempty"`
	Trade           *Trade          `json:"trade,omitempty"`
	Canceled        *Canceled       `json:"canceled,omitempty"`
	BalanceChanged  *BalanceChanged `json:"balance_changed,omitempty"`
}

type EventPayload interface {
	attach(*Event)
}

type Accepted struct {
	Command       CommandType      `json:"command"`
	OrderID       domain.OrderID   `json:"order_id,omitempty"`
	ClientOrderID string           `json:"client_order_id,omitempty"`
	AccountID     domain.AccountID `json:"account_id,omitempty"`
	Symbol        string           `json:"symbol,omitempty"`
	Side          string           `json:"side,omitempty"`
	OrderType     string           `json:"order_type,omitempty"`
	TimeInForce   string           `json:"time_in_force,omitempty"`
	Price         int64            `json:"price,omitempty"`
	MaxPrice      int64            `json:"max_price,omitempty"`
	Quantity      int64            `json:"quantity,omitempty"`
	PostOnly      bool             `json:"post_only,omitempty"`
	ExternalRef   string           `json:"external_ref,omitempty"`
	Asset         string           `json:"asset,omitempty"`
	Units         int64            `json:"units,omitempty"`
	Status        string           `json:"status,omitempty"`
	Duplicate     bool             `json:"duplicate,omitempty"`
}

type Rejected struct {
	Command     CommandType      `json:"command"`
	OrderID     domain.OrderID   `json:"order_id,omitempty"`
	AccountID   domain.AccountID `json:"account_id,omitempty"`
	Symbol      string           `json:"symbol,omitempty"`
	ExternalRef string           `json:"external_ref,omitempty"`
	Reason      string           `json:"reason"`
}

type Trade struct {
	TradeID        domain.TradeID   `json:"trade_id"`
	Symbol         string           `json:"symbol"`
	MakerOrderID   domain.OrderID   `json:"maker_order_id"`
	MakerAccountID domain.AccountID `json:"maker_account_id"`
	TakerOrderID   domain.OrderID   `json:"taker_order_id"`
	TakerAccountID domain.AccountID `json:"taker_account_id"`
	TakerSide      string           `json:"taker_side"`
	Price          int64            `json:"price"`
	Quantity       int64            `json:"quantity"`
	TakerFee       int64            `json:"taker_fee"`
	MakerFee       int64            `json:"maker_fee"`
}

type Canceled struct {
	OrderID   domain.OrderID   `json:"order_id"`
	AccountID domain.AccountID `json:"account_id"`
	Symbol    string           `json:"symbol"`
	Quantity  int64            `json:"quantity"`
	Remaining int64            `json:"remaining"`
}

type BalanceChanged struct {
	AccountID domain.AccountID `json:"account_id"`
	Asset     string           `json:"asset"`
	Available int64            `json:"available"`
	Held      int64            `json:"held"`
}

func (p *Accepted) attach(e *Event)       { e.Type, e.Accepted = EventAccepted, p }
func (p *Rejected) attach(e *Event)       { e.Type, e.Rejected = EventRejected, p }
func (p *Trade) attach(e *Event)          { e.Type, e.Trade = EventTrade, p }
func (p *Canceled) attach(e *Event)       { e.Type, e.Canceled = EventCanceled, p }
func (p *BalanceChanged) attach(e *Event) { e.Type, e.BalanceChanged = EventBalanceChanged, p }

func (e *Engine) TakeEvents() []Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	taken := e.events
	e.events = nil
	return taken
}

func (e *Engine) emit(payloads ...EventPayload) {
	for _, payload := range payloads {
		e.eventSequence++
		event := Event{Version: EventVersion, Sequence: e.eventSequence}
		if !e.current.At.IsZero() {
			event.CommandSequence, event.Time = e.current.Sequence, e.current.At.UnixNano()
		}
		payload.attach(&event)
		e.events = append(e.events, event)
	}
}

func (e *Engine) reject(rejected Rejected, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	rejected.Reason = rejectReason(err)
	e.emit(&rejected)
}

func rejectReason(err error) string {
	switch {
	case errors.Is(err, account.ErrExternalRefConflict):
		return RejectExternalRefConflict
	case errors.Is(err, account.ErrAccountSuspended):
		return RejectAccountSuspended
	case errors.Is(err, ErrUnknownAsset):
		return RejectUnknownAsset
	case errors.Is(err, ErrAssetConflict):
		return RejectAssetConflict
	case errors.Is(err, ErrInvalidSymbolDefinition):
		return string(matching.RejectInvalidSymbol)
	case errors.Is(err, domain.ErrAccountClosed):
		return RejectAccountClosed
	case errors.Is(err, ErrFeeAboveReserve):
		return RejectFeeAboveReserve
	case errors.Is(err, ErrDuplicateMarket):
		return RejectDuplicateSymbol
	default:
		return string(matching.RejectCodeFor(err))
	}
}

func orderAccepted(command CommandType, order domain.Order) Accepted {
	side, _ := order.Side().DBValue()
	orderType, _ := order.Type().DBValue()
	timeInForce, _ := order.TimeInForce().DBValue()
	price, _ := order.Price()
	maxPrice, _ := order.MaxPrice()
	return Accepted{
		Command:       command,
		OrderID:       order.ID(),
		ClientOrderID: order.ClientOrderID(),
		AccountID:     order.AccountID(),
		Symbol:        order.Symbol().Code(),
		Side:          side,
		OrderType:     orderType,
		TimeInForce:   timeInForce,
		Price:         price.Units(),
		MaxPrice:      maxPrice.Units(),
		Quantity:      order.Quantity().Units(),
		PostOnly:      order.PostOnly(),
	}
}

func tradeEvent(trade domain.Trade) *Trade {
	side, _ := trade.TakerSide().DBValue()
	return &Trade{
		TradeID:        trade.ID(),
		Symbol:         trade.Symbol().Code(),
		MakerOrderID:   trade.MakerOrderID(),
		MakerAccountID: trade.MakerAccountID(),
		TakerOrderID:   trade.TakerOrderID(),
		TakerAccountID: trade.TakerAccountID(),
		TakerSide:      side,
		Price:          trade.Price().Units(),
		Quantity:       trade.Quantity().Units(),
		TakerFee:       trade.TakerFee(),
		MakerFee:       trade.MakerFee(),
	}
}

func canceledEvent(order orderbook.OrderSnapshot, quantity, remaining int64) *Canceled {
	return &Canceled{
		OrderID:   order.ID,
		AccountID: order.AccountID,
		Symbol:    order.Symbol.Code(),
		Quantity:  quantity,
		Remaining: remaining,
	}
}

func balanceEvent(id domain.AccountID, asset domain.Asset, balance domain.Balance) *BalanceChanged {
	return &BalanceChanged{
		AccountID: id,
		Asset:     asset.Code(),
		Available: balance.Available().Units(),
		Held:      balance.Held().Units(),
	}
}

func (e *Engine) balanceEvents(fees map[domain.Asset]int64) []EventPayload {
	var changed []*BalanceChanged
	for _, change := range e.balances.Changed() {
		changed = append(changed, balanceEvent(change.AccountID, change.Balance.Asset(), change.Balance))
	}
	for asset, total := range fees {
		if total != e.fees[asset] {
			changed = append(changed, &BalanceChanged{
				AccountID: e.config.FeeAccount.ID(), Asset: asset.Code(), Available: total,
			})
		}
	}
	slices.SortFunc(changed, func(a, b *BalanceChanged) int {
		return cmp.Or(cmp.Compare(a.AccountID, b.AccountID), cmp.Compare(a.Asset, b.Asset))
	})
	payloads := make([]EventPayload, len(changed))
	for i, change := range changed {
		payloads[i] = change
	}
	return payloads
}
