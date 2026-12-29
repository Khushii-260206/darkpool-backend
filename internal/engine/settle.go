package engine

import (
	"errors"
	"fmt"
	"maps"
	"math"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/ledger"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type pending struct {
	postings []ledger.Transaction
	fees     map[domain.Asset]int64
	events   []EventPayload
}

func (e *Engine) atomically(accepted Accepted, run func(*pending) error) error {
	staged := &pending{fees: maps.Clone(e.fees)}
	e.balances.Begin()
	e.reserver.Begin()
	committed := false
	defer func() {
		if !committed {
			e.reserver.Rollback()
			e.balances.Rollback()
		}
	}()

	err := run(staged)
	if err != nil && !errors.Is(err, matching.ErrSelfTrade) {
		return err
	}
	e.emit(&accepted)
	e.emit(staged.events...)
	e.emit(e.balanceEvents(staged.fees)...)
	e.reserver.Commit()
	e.balances.Commit()
	e.fees = staged.fees
	e.postings = append(e.postings, staged.postings...)
	committed = true
	return err
}

func (e *Engine) settle(staged *pending, quantity int64) matching.Settle {
	return func(outcome matching.Outcome) error {
		for _, trade := range outcome.Trades {
			if err := e.settleTrade(staged, trade); err != nil {
				return fmt.Errorf("trade %d: %w", trade.ID(), err)
			}
			staged.events = append(staged.events, tradeEvent(trade))
		}
		for _, adjustment := range outcome.Adjustments {
			remaining := adjustment.Order.RemainingQuantity
			if adjustment.Order.Status == domain.OrderStatusCancelled {
				remaining = 0
			}
			staged.events = append(staged.events, canceledEvent(adjustment.Order, adjustment.ReleasedUnits, remaining))
			if err := e.follow(adjustment.Order); err != nil {
				return fmt.Errorf("order %d: %w", adjustment.Order.ID, err)
			}
		}
		incoming := outcome.Incoming
		open := incoming.RemainingQuantity
		if incoming.Status.IsTerminal() {
			open = 0
		}
		if canceled := quantity - incoming.FilledUnits - open; canceled > 0 {
			staged.events = append(staged.events, canceledEvent(incoming, canceled, open))
		}
		if err := e.follow(outcome.Incoming); err != nil {
			return fmt.Errorf("order %d: %w", outcome.Incoming.ID, err)
		}
		return nil
	}
}

func (e *Engine) settleTrade(staged *pending, trade domain.Trade) error {
	if _, err := e.reserver.ApplyTrade(trade); err != nil {
		return err
	}
	posting, err := ledger.SettleTrade(trade, e.config.FeeAccount)
	if err != nil {
		return err
	}

	type line struct {
		id    domain.AccountID
		asset domain.Asset
	}
	entries := posting.Entries()
	net := make(map[line]int64, len(entries))
	order := make([]line, 0, len(entries))
	for _, entry := range entries {
		key := line{entry.AccountID(), entry.Asset()}
		if _, seen := net[key]; !seen {
			order = append(order, key)
		}
		net[key] += entry.Delta()
	}

	for _, key := range order {
		delta := net[key]
		if key.id == e.config.FeeAccount.ID() {
			if delta > math.MaxInt64-staged.fees[key.asset] {
				return ErrFeeTotalOverflow
			}
			staged.fees[key.asset] += delta
			continue
		}
		owner, exists := e.accounts[key.id]
		if !exists {
			return ErrUnknownAccount
		}
		if err := e.balances.Settle(owner, key.asset, delta); err != nil {
			return err
		}
	}
	staged.postings = append(staged.postings, posting)
	return nil
}

func (e *Engine) follow(order orderbook.OrderSnapshot) error {
	if _, held := e.reserver.Reservation(order.ID); !held {
		return nil
	}
	if order.Status == domain.OrderStatusCancelled {
		_, err := e.reserver.Release(order)
		return err
	}
	return e.reserver.Resize(e.accounts[order.AccountID], order)
}
