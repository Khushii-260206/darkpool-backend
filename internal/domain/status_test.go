package domain

import "testing"

func TestOrderStatusIsTerminal(t *testing.T) {
	terminal := map[OrderStatus]bool{
		OrderStatusNew:             false,
		OrderStatusOpen:            false,
		OrderStatusPartiallyFilled: false,
		OrderStatusFilled:          true,
		OrderStatusCancelled:       true,
		OrderStatusRejected:        true,
		OrderStatusExpired:         true,
	}
	for status, want := range terminal {
		if got := status.IsTerminal(); got != want {
			t.Errorf("OrderStatus(%d).IsTerminal() = %v, want %v", status, got, want)
		}
		for next := OrderStatusNew; next <= OrderStatusExpired; next++ {
			if want && status.CanTransitionTo(next) {
				t.Errorf("terminal status %d can transition to %d", status, next)
			}
		}
	}
}

func TestSymbolStatusAccessor(t *testing.T) {
	symbol := newSymbolTestSymbol(t)
	if symbol.Status() != SymbolStatusTrading {
		t.Errorf("Status() = %d, want %d", symbol.Status(), SymbolStatusTrading)
	}
}
