package risk

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrTradeAlreadyApplied   = errors.New("trade was already applied")
	ErrFillExceedsReserved   = errors.New("fill is not covered by the reservation")
	ErrOrderNotResizable     = errors.New("order is not open, partially filled or filled")
	ErrReservationWrongAsset = errors.New("order does not match its reservation")
)

type Settlement struct {
	OrderID   domain.OrderID
	AccountID domain.AccountID
	Amount    domain.Amount
	Released  domain.Amount
}

type TradeSettlement struct {
	Buyer  Settlement
	Seller Settlement
}

type fillPlan struct {
	next       Reservation
	settlement Settlement
}

func (r *Reserver) ApplyTrade(trade domain.Trade) (TradeSettlement, error) {
	if r == nil {
		return TradeSettlement{}, ErrNilReserver
	}
	if trade.ID() <= r.lastTradeID {
		return TradeSettlement{}, ErrTradeAlreadyApplied
	}
	buyID, buyAccount := trade.TakerOrderID(), trade.TakerAccountID()
	sellID, sellAccount := trade.MakerOrderID(), trade.MakerAccountID()
	if trade.TakerSide() == domain.OrderSideSell {
		buyID, sellID = sellID, buyID
		buyAccount, sellAccount = sellAccount, buyAccount
	}

	buy, err := r.planFill(trade, buyID, buyAccount, domain.OrderSideBuy)
	if err != nil {
		return TradeSettlement{}, fmt.Errorf("buy order %d: %w", buyID, err)
	}
	sell, err := r.planFill(trade, sellID, sellAccount, domain.OrderSideSell)
	if err != nil {
		return TradeSettlement{}, fmt.Errorf("sell order %d: %w", sellID, err)
	}

	if buy.settlement.Released.Units() > 0 {
		if _, err := r.balances.Release(buyAccount, buy.settlement.Released); err != nil {
			return TradeSettlement{}, fmt.Errorf("release price improvement: %w", err)
		}
	}
	r.store(buy.next)
	r.store(sell.next)
	r.lastTradeID = trade.ID()
	return TradeSettlement{Buyer: buy.settlement, Seller: sell.settlement}, nil
}

func (r *Reserver) planFill(
	trade domain.Trade,
	id domain.OrderID,
	accountID domain.AccountID,
	side domain.OrderSide,
) (fillPlan, error) {
	current, exists := r.reservations[id]
	if !exists {
		return fillPlan{}, ErrNoReservation
	}
	if current.AccountID != accountID {
		return fillPlan{}, ErrAccountMismatch
	}
	if current.Side != side || current.Symbol != trade.Symbol() {
		return fillPlan{}, ErrReservationWrongAsset
	}
	units := trade.Quantity().Units()
	if units > current.Remaining ||
		side == domain.OrderSideBuy && trade.Price().Units() > current.Price.Units() {
		return fillPlan{}, ErrFillExceedsReserved
	}

	next := current
	next.Remaining -= units
	left, err := r.required(next.Symbol, side, next.Price, next.Remaining)
	if err != nil {
		return fillPlan{}, err
	}
	next.Amount = left
	consumed := current.Amount.Units() - left.Units()

	owed := units
	if side == domain.OrderSideBuy {
		notional, err := domain.QuoteNotional(trade.Price(), trade.Quantity())
		if err != nil {
			return fillPlan{}, fmt.Errorf("price fill: %w", err)
		}
		allowance, err := domain.Fee(notional, int64(r.maxFeeBPS))
		if err != nil {
			return fillPlan{}, fmt.Errorf("fee allowance: %w", err)
		}
		fee := trade.MakerFee()
		if trade.TakerSide() == domain.OrderSideBuy {
			fee = trade.TakerFee()
		}
		if fee > allowance.Units() {
			return fillPlan{}, ErrFillExceedsReserved
		}
		owed = notional.Units() + fee
	}
	amount, err := domain.NewAmount(current.Amount.Asset(), owed)
	if err != nil {
		return fillPlan{}, err
	}
	released, err := domain.NewAmount(current.Amount.Asset(), consumed-owed)
	if err != nil {
		return fillPlan{}, fmt.Errorf("%w: %w", ErrFillExceedsReserved, err)
	}
	return fillPlan{
		next:       next,
		settlement: Settlement{OrderID: id, AccountID: accountID, Amount: amount, Released: released},
	}, nil
}

func (r *Reserver) store(reservation Reservation) {
	if reservation.Remaining == 0 {
		delete(r.reservations, reservation.OrderID)
		return
	}
	r.reservations[reservation.OrderID] = reservation
}

func (r *Reserver) Resize(owner domain.Account, order orderbook.OrderSnapshot) error {
	if r == nil {
		return ErrNilReserver
	}
	remaining := order.RemainingQuantity
	switch order.Status {
	case domain.OrderStatusOpen, domain.OrderStatusPartiallyFilled:
	case domain.OrderStatusFilled:
		remaining = 0
	default:
		return ErrOrderNotResizable
	}
	current, exists := r.reservations[order.ID]
	if !exists {
		if order.Status == domain.OrderStatusFilled {
			return nil
		}
		return ErrNoReservation
	}
	if !owner.IsValid() {
		return ErrInvalidAccount
	}
	if owner.ID() != current.AccountID || order.AccountID != current.AccountID {
		return ErrAccountMismatch
	}
	if order.Symbol != current.Symbol || order.Side != current.Side {
		return ErrReservationWrongAsset
	}

	next := current
	next.Remaining = remaining
	if order.HasPrice {
		next.Price = order.Price
	}
	amount, err := r.required(next.Symbol, next.Side, next.Price, next.Remaining)
	if err != nil {
		return err
	}
	next.Amount = amount
	shrinks := next.Remaining <= current.Remaining && next.Price == current.Price
	if !shrinks && owner.Status() != domain.AccountStatusActive {
		return ErrAccountNotActive
	}
	if err := r.adjustHold(current, amount); err != nil {
		return err
	}
	r.store(next)
	return nil
}

func (r *Reserver) adjustHold(current Reservation, target domain.Amount) error {
	difference := target.Units() - current.Amount.Units()
	if difference == 0 {
		return nil
	}
	move := r.balances.Hold
	if difference < 0 {
		move, difference = r.balances.Release, -difference
	}
	amount, err := domain.NewAmount(target.Asset(), difference)
	if err != nil {
		return err
	}
	if _, err := move(current.AccountID, amount); err != nil {
		return fmt.Errorf("resize reservation: %w", err)
	}
	return nil
}
