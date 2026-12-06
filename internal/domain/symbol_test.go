package domain

import (
	"errors"
	"testing"
)

func TestNewSymbol(t *testing.T) {
	btc, err := NewAsset("BTC", "Bitcoin", 8)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}

	tests := []struct {
		name          string
		code          string
		baseAsset     Asset
		quoteAsset    Asset
		tickSize      uint64
		lotSize       uint64
		expectedError error
	}{
		{
			name:       "valid BTC-USDT symbol",
			code:       "BTC-USDT",
			baseAsset:  btc,
			quoteAsset: usdt,
			tickSize:   10000,
			lotSize:    100,
		},
		{
			name:          "empty symbol code",
			code:          "",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10000,
			lotSize:       100,
			expectedError: ErrEmptySymbolCode,
		},
		{
			name:          "invalid base asset",
			code:          "BTC-USDT",
			baseAsset:     Asset{},
			quoteAsset:    usdt,
			tickSize:      10000,
			lotSize:       100,
			expectedError: ErrInvalidBaseAsset,
		},
		{
			name:          "invalid quote asset",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    Asset{},
			tickSize:      10000,
			lotSize:       100,
			expectedError: ErrInvalidQuoteAsset,
		},
		{
			name:          "same base and quote asset",
			code:          "BTC-BTC",
			baseAsset:     btc,
			quoteAsset:    btc,
			tickSize:      10000,
			lotSize:       100,
			expectedError: ErrSameSymbolAssets,
		},
		{
			name:          "symbol code does not match assets",
			code:          "BTC-ETH",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10000,
			lotSize:       100,
			expectedError: ErrInvalidSymbolCode,
		},
		{
			name:          "zero tick size",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      0,
			lotSize:       100,
			expectedError: ErrInvalidTickSize,
		},
		{
			name:          "zero lot size",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10000,
			lotSize:       0,
			expectedError: ErrInvalidLotSize,
		},
		{
			name:       "surrounding whitespace in symbol code",
			code:       " BTC-USDT ",
			baseAsset:  btc,
			quoteAsset: usdt,
			tickSize:   10000,
			lotSize:    100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			symbol, err := NewSymbol(tt.code, tt.baseAsset, tt.quoteAsset, tt.tickSize, tt.lotSize)
			if tt.expectedError == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
			} else if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected error %v, got %v", tt.expectedError, err)
			}

			if tt.expectedError != nil {
				return
			}
			if symbol.Code() != "BTC-USDT" {
				t.Errorf("expected code BTC-USDT, got %q", symbol.Code())
			}
			if symbol.BaseAsset().Code() != "BTC" {
				t.Errorf("expected base asset BTC, got %q", symbol.BaseAsset().Code())
			}
			if symbol.QuoteAsset().Code() != "USDT" {
				t.Errorf("expected quote asset USDT, got %q", symbol.QuoteAsset().Code())
			}
			if symbol.TickSize() != tt.tickSize {
				t.Errorf("expected tick size %d, got %d", tt.tickSize, symbol.TickSize())
			}
			if symbol.LotSize() != tt.lotSize {
				t.Errorf("expected lot size %d, got %d", tt.lotSize, symbol.LotSize())
			}
		})
	}
}
