package domain

import "errors"

// Explicit mappings between numeric Go enums and the lowercase string values
// stored in PostgreSQL. Numeric enum values are never persisted (ADR-0002).

var ErrInvalidOrderStatus = errors.New("order status is invalid")

// DBValue returns the canonical PostgreSQL string for the OrderSide (see ADR-0002).
func (v OrderSide) DBValue() (string, error) {
	switch v {
	case OrderSideBuy:
		return "buy", nil
	case OrderSideSell:
		return "sell", nil
	default:
		return "", ErrInvalidOrderSide
	}
}

// ParseOrderSide converts a canonical PostgreSQL string back into a OrderSide.
func ParseOrderSide(s string) (OrderSide, error) {
	switch s {
	case "buy":
		return OrderSideBuy, nil
	case "sell":
		return OrderSideSell, nil
	default:
		return 0, ErrInvalidOrderSide
	}
}

// DBValue returns the canonical PostgreSQL string for the OrderType (see ADR-0002).
func (v OrderType) DBValue() (string, error) {
	switch v {
	case OrderTypeLimit:
		return "limit", nil
	case OrderTypeMarket:
		return "market", nil
	default:
		return "", ErrInvalidOrderType
	}
}

// ParseOrderType converts a canonical PostgreSQL string back into a OrderType.
func ParseOrderType(s string) (OrderType, error) {
	switch s {
	case "limit":
		return OrderTypeLimit, nil
	case "market":
		return OrderTypeMarket, nil
	default:
		return 0, ErrInvalidOrderType
	}
}

// DBValue returns the canonical PostgreSQL string for the TimeInForce (see ADR-0002).
func (v TimeInForce) DBValue() (string, error) {
	switch v {
	case TimeInForceGTC:
		return "gtc", nil
	case TimeInForceIOC:
		return "ioc", nil
	case TimeInForceFOK:
		return "fok", nil
	default:
		return "", ErrInvalidTimeInForce
	}
}

// ParseTimeInForce converts a canonical PostgreSQL string back into a TimeInForce.
func ParseTimeInForce(s string) (TimeInForce, error) {
	switch s {
	case "gtc":
		return TimeInForceGTC, nil
	case "ioc":
		return TimeInForceIOC, nil
	case "fok":
		return TimeInForceFOK, nil
	default:
		return 0, ErrInvalidTimeInForce
	}
}

// DBValue returns the canonical PostgreSQL string for the OrderStatus (see ADR-0002).
func (v OrderStatus) DBValue() (string, error) {
	switch v {
	case OrderStatusNew:
		return "new", nil
	case OrderStatusOpen:
		return "open", nil
	case OrderStatusPartiallyFilled:
		return "partially_filled", nil
	case OrderStatusFilled:
		return "filled", nil
	case OrderStatusCancelled:
		return "canceled", nil
	case OrderStatusRejected:
		return "rejected", nil
	case OrderStatusExpired:
		return "expired", nil
	default:
		return "", ErrInvalidOrderStatus
	}
}

// ParseOrderStatus converts a canonical PostgreSQL string back into a OrderStatus.
func ParseOrderStatus(s string) (OrderStatus, error) {
	switch s {
	case "new":
		return OrderStatusNew, nil
	case "open":
		return OrderStatusOpen, nil
	case "partially_filled":
		return OrderStatusPartiallyFilled, nil
	case "filled":
		return OrderStatusFilled, nil
	case "canceled":
		return OrderStatusCancelled, nil
	case "rejected":
		return OrderStatusRejected, nil
	case "expired":
		return OrderStatusExpired, nil
	default:
		return 0, ErrInvalidOrderStatus
	}
}

// DBValue returns the canonical PostgreSQL string for the SymbolStatus (see ADR-0002).
func (v SymbolStatus) DBValue() (string, error) {
	switch v {
	case SymbolStatusTrading:
		return "trading", nil
	case SymbolStatusHalted:
		return "halted", nil
	case SymbolStatusDisabled:
		return "disabled", nil
	default:
		return "", ErrInvalidSymbolStatus
	}
}

// ParseSymbolStatus converts a canonical PostgreSQL string back into a SymbolStatus.
func ParseSymbolStatus(s string) (SymbolStatus, error) {
	switch s {
	case "trading":
		return SymbolStatusTrading, nil
	case "halted":
		return SymbolStatusHalted, nil
	case "disabled":
		return SymbolStatusDisabled, nil
	default:
		return 0, ErrInvalidSymbolStatus
	}
}
