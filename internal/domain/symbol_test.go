package domain

import (
	"errors"
	"math"
	"testing"
)

func newSymbolTestAssets(t *testing.T) (Asset, Asset) {
	t.Helper()
	btc, err := NewAsset("BTC", "Bitcoin", 6)
	if err != nil {
		t.Fatalf("failed to create BTC asset: %v", err)
	}
	usdt, err := NewAsset("USDT", "Tether", 6)
	if err != nil {
		t.Fatalf("failed to create USDT asset: %v", err)
	}
	return btc, usdt
}

func newSymbolTestSymbol(t *testing.T) Symbol {
	t.Helper()
	btc, usdt := newSymbolTestAssets(t)
	symbol, err := NewSymbol(
		"BTC-USDT",
		btc,
		usdt,
		10_000,
		100,
	)
	if err != nil {
		t.Fatalf("failed to create symbol: %v", err)
	}
	return symbol
}

func TestNewSymbol(t *testing.T) {
	btc, usdt := newSymbolTestAssets(t)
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
			tickSize:   10_000,
			lotSize:    100,
		},
		{
			name:          "empty symbol code",
			code:          "",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10_000,
			lotSize:       100,
			expectedError: ErrEmptySymbolCode,
		},
		{
			name:          "invalid base asset",
			code:          "BTC-USDT",
			baseAsset:     Asset{},
			quoteAsset:    usdt,
			tickSize:      10_000,
			lotSize:       100,
			expectedError: ErrInvalidBaseAsset,
		},
		{
			name:          "invalid quote asset",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    Asset{},
			tickSize:      10_000,
			lotSize:       100,
			expectedError: ErrInvalidQuoteAsset,
		},
		{
			name:          "same base and quote asset",
			code:          "BTC-BTC",
			baseAsset:     btc,
			quoteAsset:    btc,
			tickSize:      10_000,
			lotSize:       100,
			expectedError: ErrSameSymbolAssets,
		},
		{
			name:          "symbol code does not match assets",
			code:          "BTC-ETH",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10_000,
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
			tickSize:      10_000,
			lotSize:       0,
			expectedError: ErrInvalidLotSize,
		},
		{
			name:          "lot size exceeds signed BIGINT",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10_000,
			lotSize:       uint64(math.MaxInt64) + 1,
			expectedError: ErrInvalidLotSize,
		},
		{
			name:          "tick size exceeds signed BIGINT",
			code:          "BTC-USDT",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      uint64(math.MaxInt64) + 1,
			lotSize:       100,
			expectedError: ErrInvalidTickSize,
		},
		{
			name:       "surrounding whitespace in symbol code",
			code:       " BTC-USDT ",
			baseAsset:  btc,
			quoteAsset: usdt,
			tickSize:   10_000,
			lotSize:    100,
		},
		{
			name:          "symbol code exceeds maximum length",
			code:          "ABCDEFGHIJKLMNOPQRSTUVWXYZ123456789",
			baseAsset:     btc,
			quoteAsset:    usdt,
			tickSize:      10_000,
			lotSize:       100,
			expectedError: ErrSymbolCodeTooLong,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			symbol, err := NewSymbol(
				tt.code,
				tt.baseAsset,
				tt.quoteAsset,
				tt.tickSize,
				tt.lotSize,
			)
			if tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error %v, got %v", tt.expectedError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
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
			if !symbol.IsValid() {
				t.Error("expected constructed symbol to be valid")
			}
		})
	}
}

func TestNewSymbolWithConfig(t *testing.T) {
	btc, usdt := newSymbolTestAssets(t)
	config := SymbolConfig{
		MinQuantity:  100,
		MaxQuantity:  100_000,
		PriceBandBPS: 500,
		Status:       SymbolStatusTrading,
	}
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		10_000,
		100,
		config,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if symbol.MinQuantity() != 100 {
		t.Errorf("expected minimum quantity 100, got %d", symbol.MinQuantity())
	}
	if symbol.MaxQuantity() != 100_000 {
		t.Errorf("expected maximum quantity 100000, got %d", symbol.MaxQuantity())
	}
	if symbol.PriceBandBPS() != 500 {
		t.Errorf("expected price band 500 BPS, got %d", symbol.PriceBandBPS())
	}
	if !symbol.IsTrading() {
		t.Error("expected symbol to be trading")
	}
	if !symbol.IsValid() {
		t.Error("expected configured symbol to be valid")
	}
}

func TestNewSymbolWithConfigRejectsInvalidRules(t *testing.T) {
	btc, usdt := newSymbolTestAssets(t)
	tests := []struct {
		name          string
		config        SymbolConfig
		expectedError error
	}{
		{
			name: "zero minimum quantity",
			config: SymbolConfig{
				MinQuantity: 0,
				MaxQuantity: 100_000,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMinQuantity,
		},
		{
			name: "minimum not aligned to lot",
			config: SymbolConfig{
				MinQuantity: 101,
				MaxQuantity: 100_000,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMinQuantity,
		},
		{
			name: "maximum below minimum",
			config: SymbolConfig{
				MinQuantity: 100,
				MaxQuantity: 50,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMaxQuantity,
		},
		{
			name: "maximum not aligned to lot",
			config: SymbolConfig{
				MinQuantity: 100,
				MaxQuantity: 100_001,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMaxQuantity,
		},
		{
			name: "minimum exceeds signed BIGINT",
			config: SymbolConfig{
				MinQuantity: uint64(math.MaxInt64) + 1,
				MaxQuantity: uint64(math.MaxInt64) + 1,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMinQuantity,
		},
		{
			name: "maximum exceeds signed BIGINT",
			config: SymbolConfig{
				MinQuantity: 100,
				MaxQuantity: uint64(math.MaxInt64) + 1,
				Status:      SymbolStatusTrading,
			},
			expectedError: ErrInvalidMaxQuantity,
		},
		{
			name: "price band above 100 percent",
			config: SymbolConfig{
				MinQuantity:  100,
				MaxQuantity:  100_000,
				PriceBandBPS: 10_001,
				Status:       SymbolStatusTrading,
			},
			expectedError: ErrInvalidPriceBand,
		},
		{
			name: "invalid status",
			config: SymbolConfig{
				MinQuantity: 100,
				MaxQuantity: 100_000,
				Status:      99,
			},
			expectedError: ErrInvalidSymbolStatus,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewSymbolWithConfig(
				"BTC-USDT",
				btc,
				usdt,
				10_000,
				100,
				tt.config,
			)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected %v, got %v", tt.expectedError, err)
			}
		})
	}
}

func TestSymbolValidateQuantity(t *testing.T) {
	btc, usdt := newSymbolTestAssets(t)
	symbol, err := NewSymbolWithConfig(
		"BTC-USDT",
		btc,
		usdt,
		10_000,
		100,
		SymbolConfig{
			MinQuantity: 300,
			MaxQuantity: 1_000,
			Status:      SymbolStatusTrading,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		quantity  uint64
		wantError error
	}{
		{"minimum quantity", 300, nil},
		{"valid quantity", 500, nil},
		{"maximum quantity", 1_000, nil},
		{"below minimum", 200, ErrQuantityBelowMinimum},
		{"zero", 0, ErrInvalidQuantity},
		{"above maximum", 1_100, ErrInvalidQuantity},
		{"not aligned to lot", 150, ErrQuantityNotOnLot},
		{"exceeds signed BIGINT", uint64(math.MaxInt64) + 1, ErrInvalidQuantity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := symbol.ValidateQuantity(tt.quantity)
			if !errors.Is(err, tt.wantError) {
				t.Fatalf("expected %v, got %v", tt.wantError, err)
			}
		})
	}
}

func TestSymbolValidateQuantityRejectsInvalidSymbol(t *testing.T) {
	var symbol Symbol
	err := symbol.ValidateQuantity(100)
	if !errors.Is(err, ErrInvalidQuantitySymbol) {
		t.Errorf("expected %v, got %v", ErrInvalidQuantitySymbol, err)
	}
}

func TestSymbolIsValid(t *testing.T) {
	symbol := newSymbolTestSymbol(t)
	if !symbol.IsValid() {
		t.Fatal("expected valid symbol to return true")
	}
	var zeroSymbol Symbol
	if zeroSymbol.IsValid() {
		t.Error("zero-value symbol should be invalid")
	}
}

func TestSymbolStatusIsValid(t *testing.T) {
	tests := []struct {
		name   string
		status SymbolStatus
		want   bool
	}{
		{"trading", SymbolStatusTrading, true},
		{"halted", SymbolStatusHalted, true},
		{"disabled", SymbolStatusDisabled, true},
		{"zero status", SymbolStatus(0), false},
		{"unknown status", SymbolStatus(99), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.IsValid(); got != tt.want {
				t.Errorf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSymbolIsTrading(t *testing.T) {
	btc, usdt := newSymbolTestAssets(t)
	tests := []struct {
		name   string
		status SymbolStatus
		want   bool
	}{
		{"trading symbol", SymbolStatusTrading, true},
		{"halted symbol", SymbolStatusHalted, false},
		{"disabled symbol", SymbolStatusDisabled, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			symbol, err := NewSymbolWithConfig(
				"BTC-USDT",
				btc,
				usdt,
				10_000,
				100,
				SymbolConfig{
					MinQuantity: 100,
					MaxQuantity: 100_000,
					Status:      tt.status,
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			if got := symbol.IsTrading(); got != tt.want {
				t.Errorf("IsTrading() = %v, want %v", got, tt.want)
			}
		})
	}
}
