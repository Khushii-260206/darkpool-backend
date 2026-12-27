package matching

import (
	"context"
	"errors"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

type RejectCode string

const (
	RejectNone                      RejectCode = ""
	RejectInternalError             RejectCode = "INTERNAL_ERROR"
	RejectInvalidOrderID            RejectCode = "INVALID_ORDER_ID"
	RejectInvalidAccount            RejectCode = "INVALID_ACCOUNT"
	RejectInvalidClientOrderID      RejectCode = "INVALID_CLIENT_ORDER_ID"
	RejectClientOrderIDTooLong      RejectCode = "CLIENT_ORDER_ID_TOO_LONG"
	RejectDuplicateOrder            RejectCode = "DUPLICATE_ORDER"
	RejectInvalidOrderStatus        RejectCode = "INVALID_ORDER_STATUS"
	RejectInvalidSymbol             RejectCode = "INVALID_SYMBOL"
	RejectSymbolMismatch            RejectCode = "SYMBOL_MISMATCH"
	RejectSymbolNotTrading          RejectCode = "SYMBOL_NOT_TRADING"
	RejectInvalidSide               RejectCode = "INVALID_SIDE"
	RejectInvalidOrderType          RejectCode = "INVALID_ORDER_TYPE"
	RejectInvalidTimeInForce        RejectCode = "INVALID_TIME_IN_FORCE"
	RejectMarketRequiresIOCOrFOK    RejectCode = "MARKET_REQUIRES_IOC_OR_FOK"
	RejectPostOnlyRequiresLimit     RejectCode = "POST_ONLY_REQUIRES_LIMIT"
	RejectPostOnlyRequiresGTC       RejectCode = "POST_ONLY_REQUIRES_GTC"
	RejectPostOnlyWouldTrade        RejectCode = "POST_ONLY_WOULD_TRADE"
	RejectPriceRequired             RejectCode = "PRICE_REQUIRED"
	RejectPriceNotAllowed           RejectCode = "PRICE_NOT_ALLOWED"
	RejectInvalidPrice              RejectCode = "INVALID_PRICE"
	RejectPriceNotOnTick            RejectCode = "PRICE_NOT_ON_TICK"
	RejectPriceOutsideBand          RejectCode = "PRICE_OUTSIDE_BAND"
	RejectPriceBandReferenceMissing RejectCode = "PRICE_BAND_REFERENCE_UNAVAILABLE"
	RejectInvalidQuantity           RejectCode = "INVALID_QUANTITY"
	RejectQuantityNotOnLot          RejectCode = "QUANTITY_NOT_ON_LOT"
	RejectQuantityBelowMinimum      RejectCode = "QUANTITY_BELOW_MINIMUM"
	RejectQuantityAboveMaximum      RejectCode = "QUANTITY_ABOVE_MAXIMUM"
	RejectInsufficientLiquidity     RejectCode = "INSUFFICIENT_LIQUIDITY"
	RejectSelfTrade                 RejectCode = "SELF_TRADE"
	RejectEngineUnavailable         RejectCode = "ENGINE_UNAVAILABLE"
	RejectRequestCanceled           RejectCode = "REQUEST_CANCELED"
	RejectOrderNotFound             RejectCode = "ORDER_NOT_FOUND"
	RejectNotionalTooLarge          RejectCode = "NOTIONAL_TOO_LARGE"
	RejectInvalidAmend              RejectCode = "INVALID_AMEND"
	RejectInsufficientFunds         RejectCode = "INSUFFICIENT_FUNDS"
	RejectAccountNotActive          RejectCode = "ACCOUNT_NOT_ACTIVE"
)

var rejectRules = []struct {
	err  error
	code RejectCode
}{
	{domain.ErrInvalidOrderID, RejectInvalidOrderID},
	{domain.ErrInvalidOrderAccount, RejectInvalidAccount},
	{domain.ErrInvalidClientOrderID, RejectInvalidClientOrderID},
	{domain.ErrClientOrderIDTooLong, RejectClientOrderIDTooLong},
	{orderbook.ErrDuplicateOrder, RejectDuplicateOrder},
	{ErrInvalidOrderStatus, RejectInvalidOrderStatus},
	{orderbook.ErrInvalidIncomingOrderStatus, RejectInvalidOrderStatus},
	{domain.ErrInvalidOrderSymbol, RejectInvalidSymbol},
	{domain.ErrInvalidPriceSymbol, RejectInvalidSymbol},
	{domain.ErrInvalidQuantitySymbol, RejectInvalidSymbol},
	{ErrOrderSymbolMismatch, RejectSymbolMismatch},
	{orderbook.ErrOrderSymbolMismatch, RejectSymbolMismatch},
	{domain.ErrOrderPriceSymbolMismatch, RejectSymbolMismatch},
	{domain.ErrOrderQuantitySymbolMismatch, RejectSymbolMismatch},
	{domain.ErrSymbolNotTrading, RejectSymbolNotTrading},
	{domain.ErrInvalidOrderSide, RejectInvalidSide},
	{orderbook.ErrInvalidOrderSide, RejectInvalidSide},
	{ErrInvalidOrderSide, RejectInvalidSide},
	{domain.ErrInvalidOrderType, RejectInvalidOrderType},
	{orderbook.ErrInvalidOrderType, RejectInvalidOrderType},
	{ErrInvalidOrderType, RejectInvalidOrderType},
	{domain.ErrInvalidTimeInForce, RejectInvalidTimeInForce},
	{ErrInvalidOrderTIF, RejectInvalidTimeInForce},
	{domain.ErrMarketOrderRequiresIOC, RejectMarketRequiresIOCOrFOK},
	{domain.ErrPostOnlyRequiresLimit, RejectPostOnlyRequiresLimit},
	{domain.ErrPostOnlyRequiresGTC, RejectPostOnlyRequiresGTC},
	{ErrPostOnlyWouldTrade, RejectPostOnlyWouldTrade},
	{domain.ErrLimitOrderPriceRequired, RejectPriceRequired},
	{domain.ErrMaxPriceRequired, RejectPriceRequired},
	{domain.ErrMaxPriceNotAllowed, RejectPriceNotAllowed},
	{domain.ErrMarketOrderPriceNotAllowed, RejectPriceNotAllowed},
	{domain.ErrPriceNotOnTick, RejectPriceNotOnTick},
	{domain.ErrInvalidPrice, RejectInvalidPrice},
	{domain.ErrInvalidOrderPrice, RejectInvalidPrice},
	{ErrInvalidOrderPrice, RejectInvalidPrice},
	{ErrPriceOutsideBand, RejectPriceOutsideBand},
	{ErrInvalidPriceBandReference, RejectPriceBandReferenceMissing},
	{domain.ErrQuantityNotOnLot, RejectQuantityNotOnLot},
	{domain.ErrQuantityBelowMinimum, RejectQuantityBelowMinimum},
	{domain.ErrQuantityAboveMaximum, RejectQuantityAboveMaximum},
	{domain.ErrInvalidQuantity, RejectInvalidQuantity},
	{domain.ErrInvalidOrderQuantity, RejectInvalidQuantity},
	{ErrInsufficientLiquidity, RejectInsufficientLiquidity},
	{ErrSelfTrade, RejectSelfTrade},
	{domain.ErrInsufficientAvailable, RejectInsufficientFunds},
	{domain.ErrAccountNotActive, RejectAccountNotActive},
	{domain.ErrAccountMismatch, RejectInvalidAccount},
	{domain.ErrAlreadyReserved, RejectDuplicateOrder},
	{domain.ErrReservationOverflow, RejectNotionalTooLarge},
	{domain.ErrInvalidOrderStatus, RejectInvalidOrderStatus},
	{ErrOrderNotOpen, RejectOrderNotFound},
	{domain.ErrOrderNotAmendable, RejectInvalidAmend},
	{domain.ErrAmendQuantityNotAboveFilled, RejectInvalidAmend},
	{domain.ErrNotionalOverflow, RejectNotionalTooLarge},
	{domain.ErrInvalidSymbolStatus, RejectInvalidSymbol},
	{ErrEngineUnavailable, RejectEngineUnavailable},
	{ErrWorkerClosed, RejectEngineUnavailable},
	{context.Canceled, RejectRequestCanceled},
	{context.DeadlineExceeded, RejectRequestCanceled},
}

func RejectCodeFor(err error) RejectCode {
	if err == nil {
		return RejectNone
	}
	for _, rule := range rejectRules {
		if errors.Is(err, rule.err) {
			return rule.code
		}
	}
	return RejectInternalError
}
