package domain

import "errors"

var (
	ErrAccountNotActive    = errors.New("account is not active")
	ErrAccountMismatch     = errors.New("order belongs to another account")
	ErrAlreadyReserved     = errors.New("order already has a reservation")
	ErrReservationOverflow = errors.New("reservation exceeds the supported integer range")
)
