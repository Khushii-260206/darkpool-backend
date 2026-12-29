package risk

import (
	"errors"
	"fmt"
	"math"
	"math/bits"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/account"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

const basisPoints = 10_000

var (
	ErrNilBalances         = errors.New("risk balances are nil")
	ErrNilReserver         = errors.New("reserver is nil")
	ErrInvalidMaxFee       = errors.New("max fee must not exceed 100 percent")
	ErrInvalidAccount      = domain.ErrInvalidOrderAccount
	ErrAccountNotActive    = domain.ErrAccountNotActive
	ErrAccountMismatch     = domain.ErrAccountMismatch
	ErrNilOrder            = errors.New("order is nil")
	ErrNotNewOrder         = fmt.Errorf("%w: only a new order can be reserved", domain.ErrInvalidOrderStatus)
	ErrNotBuyOrder         = errors.New("order is not a buy")
	ErrNotSellOrder        = errors.New("order is not a sell")
	ErrAlreadyReserved     = domain.ErrAlreadyReserved
	ErrReservationOverflow = domain.ErrReservationOverflow
)

type Reservation struct {
	OrderID   domain.OrderID
	AccountID domain.AccountID
	Symbol    domain.Symbol
	Side      domain.OrderSide
	Price     domain.Price
	Remaining int64
	Amount    domain.Amount
}

type Reserver struct {
	balances     *account.Balances
	maxFeeBPS    uint32
	reservations map[domain.OrderID]Reservation
	lastTradeID  domain.TradeID
	undo         map[domain.OrderID]*Reservation
	undoTradeID  domain.TradeID
}

func NewReserver(balances *account.Balances, maxFeeBPS uint32) (*Reserver, error) {
	if balances == nil {
		return nil, ErrNilBalances
	}
	if maxFeeBPS > basisPoints {
		return nil, ErrInvalidMaxFee
	}
	return &Reserver{
		balances:     balances,
		maxFeeBPS:    maxFeeBPS,
		reservations: make(map[domain.OrderID]Reservation),
	}, nil
}

func (r *Reserver) Reservation(id domain.OrderID) (Reservation, bool) {
	if r == nil {
		return Reservation{}, false
	}
	reservation, exists := r.reservations[id]
	return reservation, exists
}

func (r *Reserver) ReserveBuy(owner domain.Account, order *domain.Order) (Reservation, error) {
	if r == nil {
		return Reservation{}, ErrNilReserver
	}
	if err := r.check(owner, order); err != nil {
		return Reservation{}, err
	}
	if order.Side() != domain.OrderSideBuy {
		return Reservation{}, ErrNotBuyOrder
	}
	price, hasPrice := order.Price()
	if order.Type() == domain.OrderTypeMarket {
		price, hasPrice = order.MaxPrice()
	}
	if !hasPrice {
		return Reservation{}, domain.ErrMaxPriceRequired
	}
	return r.reserve(order, price)
}

func (r *Reserver) ReserveSell(owner domain.Account, order *domain.Order) (Reservation, error) {
	if r == nil {
		return Reservation{}, ErrNilReserver
	}
	if err := r.check(owner, order); err != nil {
		return Reservation{}, err
	}
	if order.Side() != domain.OrderSideSell {
		return Reservation{}, ErrNotSellOrder
	}
	price, _ := order.Price()
	return r.reserve(order, price)
}

func (r *Reserver) check(owner domain.Account, order *domain.Order) error {
	if order == nil {
		return ErrNilOrder
	}
	if !owner.IsValid() {
		return ErrInvalidAccount
	}
	if owner.ID() != order.AccountID() {
		return ErrAccountMismatch
	}
	if owner.Status() != domain.AccountStatusActive {
		return ErrAccountNotActive
	}
	if order.Status() != domain.OrderStatusNew {
		return ErrNotNewOrder
	}
	if _, exists := r.reservations[order.ID()]; exists {
		return ErrAlreadyReserved
	}
	return nil
}

func (r *Reserver) reserve(order *domain.Order, price domain.Price) (Reservation, error) {
	amount, err := r.required(order.Symbol(), order.Side(), price, order.Quantity().Units())
	if err != nil {
		return Reservation{}, err
	}
	if _, err := r.balances.Hold(order.AccountID(), amount); err != nil {
		return Reservation{}, fmt.Errorf("reserve funds: %w", err)
	}
	reservation := Reservation{
		OrderID:   order.ID(),
		AccountID: order.AccountID(),
		Symbol:    order.Symbol(),
		Side:      order.Side(),
		Price:     price,
		Remaining: order.Quantity().Units(),
		Amount:    amount,
	}
	r.put(reservation)
	return reservation, nil
}

func (r *Reserver) required(
	symbol domain.Symbol,
	side domain.OrderSide,
	price domain.Price,
	units int64,
) (domain.Amount, error) {
	if units == 0 {
		asset := symbol.QuoteAsset()
		if side == domain.OrderSideSell {
			asset = symbol.BaseAsset()
		}
		return domain.NewAmount(asset, 0)
	}
	if side == domain.OrderSideSell {
		return domain.NewAmount(symbol.BaseAsset(), units)
	}
	quantity, err := domain.NewQuantity(symbol, units)
	if err != nil {
		return domain.Amount{}, fmt.Errorf("size buy order: %w", err)
	}
	notional, err := domain.QuoteNotional(price, quantity)
	if err != nil {
		return domain.Amount{}, fmt.Errorf("price buy order: %w", err)
	}
	return withMaxFee(notional, r.maxFeeBPS)
}

func withMaxFee(notional domain.Amount, maxFeeBPS uint32) (domain.Amount, error) {
	high, low := bits.Mul64(uint64(notional.Units()), uint64(maxFeeBPS))
	low, carry := bits.Add64(low, basisPoints-1, 0)
	fee, _ := bits.Div64(high+carry, low, basisPoints)
	if fee > uint64(math.MaxInt64-notional.Units()) {
		return domain.Amount{}, ErrReservationOverflow
	}
	return domain.NewAmount(notional.Asset(), notional.Units()+int64(fee))
}
