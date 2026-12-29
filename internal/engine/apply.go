package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

var (
	ErrInvalidStamp            = errors.New("command stamp is invalid")
	ErrUnknownAsset            = errors.New("asset is not part of any symbol")
	ErrAssetConflict           = errors.New("asset is already defined differently")
	ErrInvalidSymbolDefinition = errors.New("symbol definition is invalid")
)

type Stamp struct {
	Sequence     int64
	At           time.Time
	FirstTradeID domain.TradeID
}

func (s Stamp) orderID() domain.OrderID {
	return domain.OrderID(s.Sequence)
}

func (s Stamp) execution(takerBPS, makerBPS int64) matching.ExecutionMetadata {
	return matching.ExecutionMetadata{
		FirstTradeID: s.FirstTradeID, Sequence: s.Sequence, ExecutedAt: s.At,
		TakerFeeBPS: takerBPS, MakerFeeBPS: makerBPS,
	}
}

func (e *Engine) Apply(command Command, stamp Stamp) ([]Event, error) {
	if err := command.Validate(); err != nil {
		return nil, err
	}
	before, err := e.begin(stamp)
	if err != nil {
		return nil, err
	}
	rejected := Rejected{Command: command.Type}
	switch command.Type {
	case CommandPlaceOrder:
		p := command.PlaceOrder
		rejected.OrderID, rejected.AccountID, rejected.Symbol = stamp.orderID(), p.AccountID, p.Symbol
		err = e.applyPlaceOrder(*p, stamp)
	case CommandCancel:
		p := command.Cancel
		_, err = e.Cancel(context.Background(), p.OrderID, p.AccountID)
	case CommandAmend:
		p := command.Amend
		rejected.OrderID, rejected.AccountID = p.OrderID, p.AccountID
		err = e.applyAmend(*p, stamp)
	case CommandDeposit:
		p := command.Deposit
		rejected.AccountID, rejected.ExternalRef = p.AccountID, p.ExternalRef
		var amount domain.Amount
		if amount, err = e.amount(p.Asset, p.Units); err == nil {
			_, err = e.Deposit(p.ExternalRef, p.AccountID, amount, stamp.Sequence, stamp.At)
		}
	case CommandWithdraw:
		p := command.Withdraw
		rejected.AccountID, rejected.ExternalRef = p.AccountID, p.ExternalRef
		var amount domain.Amount
		if amount, err = e.amount(p.Asset, p.Units); err == nil {
			_, err = e.Withdraw(p.ExternalRef, p.AccountID, amount, stamp.Sequence, stamp.At)
		}
	case CommandAddSymbol:
		p := command.AddSymbol
		rejected.Symbol = p.Base.Code + "-" + p.Quote.Code
		err = e.applyAddSymbol(*p)
	case CommandSetSymbolStatus:
		p := command.SetSymbolStatus
		var status domain.SymbolStatus
		if status, err = domain.ParseSymbolStatus(p.Status); err == nil {
			err = e.SetStatus(p.Symbol, status)
		}
	case CommandSetAccount:
		p := command.SetAccount
		rejected.AccountID = p.AccountID
		err = e.applySetAccount(*p, stamp)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil && e.eventSequence == before {
		e.reject(rejected, err)
	}
	events := e.events
	e.events = nil
	e.current = Stamp{}
	for _, event := range events {
		if event.Trade != nil {
			e.lastTradeID = event.Trade.TradeID
		}
	}
	return events, err
}

func (e *Engine) begin(stamp Stamp) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if stamp.At.IsZero() || stamp.Sequence != e.lastSequence+1 || stamp.FirstTradeID != e.lastTradeID+1 {
		return 0, fmt.Errorf("%w: want sequence %d and first trade ID %d, got %d and %d",
			ErrInvalidStamp, e.lastSequence+1, e.lastTradeID+1, stamp.Sequence, stamp.FirstTradeID)
	}
	e.lastSequence, e.current = stamp.Sequence, stamp
	return e.eventSequence, nil
}

func (e *Engine) nextStamp(at time.Time) Stamp {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Stamp{Sequence: e.lastSequence + 1, At: at.UTC().Round(0), FirstTradeID: e.lastTradeID + 1}
}

func (e *Engine) symbol(code string) (domain.Symbol, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	target, exists := e.markets[code]
	if !exists {
		return domain.Symbol{}, ErrUnknownMarket
	}
	return target.book.Symbol(), nil
}

func (e *Engine) amount(code string, units int64) (domain.Amount, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	asset, exists := e.assets[code]
	if !exists {
		return domain.Amount{}, ErrUnknownAsset
	}
	return domain.NewAmount(asset, units)
}

func (e *Engine) applyPlaceOrder(p PlaceOrder, stamp Stamp) error {
	symbol, err := e.symbol(p.Symbol)
	if err != nil {
		return err
	}
	side, err := domain.ParseOrderSide(p.Side)
	if err != nil {
		return err
	}
	orderType, err := domain.ParseOrderType(p.OrderType)
	if err != nil {
		return err
	}
	timeInForce, err := domain.ParseTimeInForce(p.TimeInForce)
	if err != nil {
		return err
	}
	price, err := optionalPrice(symbol, p.Price)
	if err != nil {
		return err
	}
	quantity, err := domain.NewQuantity(symbol, p.Quantity)
	if err != nil {
		return err
	}
	order, err := domain.NewOrder(stamp.orderID(), p.ClientOrderID, p.AccountID, symbol, side, orderType,
		timeInForce, price, quantity, p.PostOnly, stamp.Sequence, stamp.At)
	if err != nil {
		return err
	}
	if p.MaxPrice != 0 {
		maxPrice, err := domain.NewPrice(symbol, p.MaxPrice)
		if err != nil {
			return err
		}
		if order, err = order.WithMaxPrice(maxPrice); err != nil {
			return err
		}
	}
	execution := stamp.execution(p.TakerFeeBPS, p.MakerFeeBPS)
	if execution.ReferencePrice, err = optionalPrice(symbol, p.ReferencePrice); err != nil {
		return err
	}
	_, err = e.SubmitDetailed(context.Background(), &order, execution)
	return err
}

func (e *Engine) applyAmend(p Amend, stamp Stamp) error {
	e.mu.Lock()
	_, current, err := e.resting(p.OrderID, p.AccountID)
	e.mu.Unlock()
	if err != nil {
		return err
	}
	price, err := domain.NewPrice(current.Symbol, p.Price)
	if err != nil {
		return err
	}
	quantity, err := domain.NewQuantity(current.Symbol, p.Quantity)
	if err != nil {
		return err
	}
	execution := stamp.execution(p.TakerFeeBPS, p.MakerFeeBPS)
	if execution.ReferencePrice, err = optionalPrice(current.Symbol, p.ReferencePrice); err != nil {
		return err
	}
	_, err = e.Amend(context.Background(), matching.Amendment{
		OrderID: p.OrderID, AccountID: p.AccountID, Price: price, Quantity: quantity,
	}, execution)
	return err
}

func (e *Engine) applyAddSymbol(p AddSymbol) error {
	invalid := func(err error) error {
		return fmt.Errorf("%w: %w", ErrInvalidSymbolDefinition, err)
	}
	base, err := domain.NewAsset(p.Base.Code, p.Base.Name, p.Base.Precision)
	if err != nil {
		return invalid(err)
	}
	quote, err := domain.NewAsset(p.Quote.Code, p.Quote.Name, p.Quote.Precision)
	if err != nil {
		return invalid(err)
	}
	status, err := domain.ParseSymbolStatus(p.Status)
	if err != nil {
		return invalid(err)
	}
	symbol, err := domain.NewSymbolWithConfig(base.Code()+"-"+quote.Code(), base, quote, p.TickSize, p.LotSize,
		domain.SymbolConfig{
			MinQuantity: p.MinQuantity, MaxQuantity: p.MaxQuantity,
			PriceBandBPS: p.PriceBandBPS, Status: status,
		})
	if err != nil {
		return invalid(err)
	}
	modes := map[string]matching.SelfTradePrevention{
		STPCancelNewest:  matching.SelfTradeCancelNewest,
		STPCancelOldest:  matching.SelfTradeCancelOldest,
		STPDecrementBoth: matching.SelfTradeDecrementBoth,
	}
	return e.AddMarket(symbol, matching.WithSelfTradePrevention(modes[p.SelfTradePrevention]))
}

func (e *Engine) applySetAccount(p SetAccount, stamp Stamp) error {
	e.mu.Lock()
	owner, exists := e.accounts[p.AccountID]
	e.mu.Unlock()
	var err error
	if !exists {
		if owner, err = domain.NewAccountWithTypeAt(p.AccountID, domain.AccountTypeUser, stamp.At); err != nil {
			return err
		}
	}
	if owner.Status() != p.Status {
		switch p.Status {
		case domain.AccountStatusActive:
			err = owner.Reactivate()
		case domain.AccountStatusSuspended:
			err = owner.Suspend()
		case domain.AccountStatusClosed:
			err = owner.Close()
		}
		if err != nil {
			return err
		}
	}
	return e.SetAccount(owner)
}

func optionalPrice(symbol domain.Symbol, units int64) (*domain.Price, error) {
	if units == 0 {
		return nil, nil
	}
	price, err := domain.NewPrice(symbol, units)
	if err != nil {
		return nil, err
	}
	return &price, nil
}
