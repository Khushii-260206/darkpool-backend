package matching

import (
	"errors"
	"testing"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/orderbook"
)

func resting(t *testing.T, book *orderbook.OrderBook, order *domain.Order) orderbook.OrderSnapshot {
	t.Helper()
	snapshot, exists := book.GetOrderSnapshot(order.ID())
	if !exists {
		t.Fatalf("order %d is not resting in the book", order.ID())
	}
	return snapshot
}

func TestEngineCannotResumeBookOfNonTradingSymbol(t *testing.T) {
	symbol, _, _, _ := newMatchingTestSetup(t)
	halted, err := domain.NewSymbolWithConfig(symbol.Code(), symbol.BaseAsset(), symbol.QuoteAsset(),
		symbol.TickSize(), symbol.LotSize(), domain.SymbolConfig{
			MinQuantity: symbol.MinQuantity(),
			MaxQuantity: symbol.MaxQuantity(),
			Status:      domain.SymbolStatusHalted,
		})
	if err != nil {
		t.Fatal(err)
	}
	book, err := orderbook.NewOrderBook(halted)
	if err != nil {
		t.Fatal(err)
	}
	engine := newMatchingTestEngine(t, book)
	if err := engine.SetStatus(domain.SymbolStatusTrading); !errors.Is(err, domain.ErrSymbolNotTrading) {
		t.Fatalf("SetStatus() error = %v, want %v", err, domain.ErrSymbolNotTrading)
	}
}
