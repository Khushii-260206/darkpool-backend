package ledger

import (
	"errors"
	"fmt"
	"math"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidFeeAccount = errors.New("fee account must be a valid fee account that is not a party to the trade")
	ErrInvalidTradeFees  = errors.New("trade fees are negative, exceed the notional or overflow")
)

func SettleTrade(trade domain.Trade, feeAccount domain.Account) (Transaction, error) {
	buyer, seller := trade.TakerAccountID(), trade.MakerAccountID()
	buyerFee, sellerFee := trade.TakerFee(), trade.MakerFee()
	if trade.TakerSide() == domain.OrderSideSell {
		buyer, seller = seller, buyer
		buyerFee, sellerFee = sellerFee, buyerFee
	}
	if !feeAccount.IsValid() || feeAccount.Type() != domain.AccountTypeFee ||
		feeAccount.ID() == buyer || feeAccount.ID() == seller {
		return Transaction{}, ErrInvalidFeeAccount
	}
	notional, err := domain.QuoteNotional(trade.Price(), trade.Quantity())
	if err != nil {
		return Transaction{}, fmt.Errorf("price trade %d: %w", trade.ID(), err)
	}
	if buyerFee < 0 || sellerFee < 0 ||
		buyerFee > notional.Units() || sellerFee > notional.Units() ||
		buyerFee > math.MaxInt64-sellerFee {
		return Transaction{}, ErrInvalidTradeFees
	}

	base, quote := trade.Symbol().BaseAsset(), trade.Symbol().QuoteAsset()
	quantity := trade.Quantity().Units()
	lines := []Entry{
		{buyer, quote, EntryPrincipal, -notional.Units()},
		{seller, quote, EntryPrincipal, notional.Units()},
		{seller, base, EntryPrincipal, -quantity},
		{buyer, base, EntryPrincipal, quantity},
		{buyer, quote, EntryFee, -buyerFee},
		{seller, quote, EntryFee, -sellerFee},
		{feeAccount.ID(), quote, EntryFee, buyerFee + sellerFee},
	}
	entries := make([]Entry, 0, len(lines))
	for _, line := range lines {
		if line.delta != 0 {
			entries = append(entries, line)
		}
	}
	return NewTradeTransaction(trade.ID(), trade.Sequence(), trade.ExecutedAt(), entries)
}
