package matching

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type SelfTradePrevention uint8

const (
	SelfTradeCancelNewest SelfTradePrevention = iota
	SelfTradeCancelOldest
	SelfTradeDecrementBoth
)

var ErrInvalidSelfTradePrevention = errors.New("self-trade prevention mode is invalid")

func (m SelfTradePrevention) IsValid() bool {
	return m <= SelfTradeDecrementBoth
}

type EngineOption func(*Engine)

func WithSelfTradePrevention(mode SelfTradePrevention) EngineOption {
	return func(e *Engine) {
		e.selfTradePrevention = mode
	}
}

func (p *matchingPlan) decrementBoth(maker orderbook.OrderSnapshot) (bool, error) {
	taker := &p.Incoming
	takerRemaining := taker.RemainingQuantity()
	overlap, err := domain.NewQuantity(taker.Symbol(), min(takerRemaining, maker.RemainingQuantity))
	if err != nil {
		return false, fmt.Errorf("create decrement quantity: %w", err)
	}
	if overlap.Units() == maker.RemainingQuantity {
		p.Cancels = append(p.Cancels, maker.ID)
	} else {
		p.Decrements = append(p.Decrements, orderbook.Fill{OrderID: maker.ID, Quantity: overlap})
	}
	if overlap.Units() == takerRemaining {
		if err := taker.Cancel(); err != nil {
			return false, fmt.Errorf("cancel decremented incoming order: %w", err)
		}
		return false, nil
	}
	if err := taker.Decrement(overlap); err != nil {
		return false, fmt.Errorf("decrement incoming order: %w", err)
	}
	return true, nil
}
