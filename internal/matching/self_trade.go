package matching

import "errors"

type SelfTradePrevention uint8

const SelfTradeCancelNewest SelfTradePrevention = iota

var ErrInvalidSelfTradePrevention = errors.New("self-trade prevention mode is invalid")

func (m SelfTradePrevention) IsValid() bool {
	return m == SelfTradeCancelNewest
}

type EngineOption func(*Engine)

func WithSelfTradePrevention(mode SelfTradePrevention) EngineOption {
	return func(e *Engine) {
		e.selfTradePrevention = mode
	}
}
