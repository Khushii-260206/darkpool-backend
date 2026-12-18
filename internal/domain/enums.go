package domain

import "errors"

var ErrInvalidOrderStatus = errors.New("order status is invalid")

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
