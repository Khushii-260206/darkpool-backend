package risk

import (
	"errors"
	"fmt"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

var (
	ErrNoReservation  = errors.New("order has no reservation")
	ErrOrderStillOpen = errors.New("order is not canceled, expired or rejected")
)

func (r *Reserver) Release(order orderbook.OrderSnapshot) (Reservation, error) {
	if r == nil {
		return Reservation{}, ErrNilReserver
	}
	reservation, exists := r.reservations[order.ID]
	if !exists {
		return Reservation{}, ErrNoReservation
	}
	if order.AccountID != reservation.AccountID {
		return Reservation{}, ErrAccountMismatch
	}
	switch order.Status {
	case domain.OrderStatusCancelled, domain.OrderStatusExpired, domain.OrderStatusRejected:
	default:
		return Reservation{}, ErrOrderStillOpen
	}
	if _, err := r.balances.Release(reservation.AccountID, reservation.Amount); err != nil {
		return Reservation{}, fmt.Errorf("release funds: %w", err)
	}
	delete(r.reservations, order.ID)
	return reservation, nil
}
