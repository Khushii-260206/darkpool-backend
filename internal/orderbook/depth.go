package orderbook

import (
	"errors"
	"math"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
)

var (
	ErrInvalidDepthLimit = errors.New("depth limit must be positive")
	ErrDepthOverflow     = errors.New("depth quantity exceeds the supported integer range")
)

type DepthLevel struct {
	Price      domain.Price
	Quantity   int64
	OrderCount int
}

type Depth struct {
	Bids []DepthLevel
	Asks []DepthLevel
}

func (o *OrderBook) Depth(limit int) (Depth, error) {
	if limit <= 0 {
		return Depth{}, ErrInvalidDepthLimit
	}
	bids, err := depthLevels(o.bids, limit)
	if err != nil {
		return Depth{}, err
	}
	asks, err := depthLevels(o.asks, limit)
	if err != nil {
		return Depth{}, err
	}
	return Depth{Bids: bids, Asks: asks}, nil
}

func depthLevels(levels []*PriceLevel, limit int) ([]DepthLevel, error) {
	count := min(limit, len(levels))
	result := make([]DepthLevel, 0, count)
	for _, level := range levels[:count] {
		depth := DepthLevel{Price: level.Price()}
		for element := level.orders.Front(); element != nil; element = element.Next() {
			order, ok := element.Value.(*domain.Order)
			if !ok || order == nil {
				return nil, ErrCorruptPriceLevelOrder
			}
			remaining := order.RemainingQuantity()
			if remaining > math.MaxInt64-depth.Quantity {
				return nil, ErrDepthOverflow
			}
			depth.Quantity += remaining
			depth.OrderCount++
		}
		result = append(result, depth)
	}
	return result, nil
}
