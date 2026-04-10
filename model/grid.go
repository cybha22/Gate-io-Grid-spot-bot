package model

import (
	"sync"

	"github.com/shopspring/decimal"
)

type GridLevel struct {
	Index   int             `json:"index"`
	Price   decimal.Decimal `json:"price"`
	Side    string          `json:"side"`
	Amount  decimal.Decimal `json:"amount"`
	OrderID string          `json:"order_id"`
	Status  string          `json:"status"`
	Filled  decimal.Decimal `json:"filled"`
}

type PairConstraint struct {
	AmountPrecision int32           `json:"amount_precision"`
	PricePrecision  int32           `json:"price_precision"`
	MinBaseAmount   decimal.Decimal `json:"min_base_amount"`
	MinQuoteAmount  decimal.Decimal `json:"min_quote_amount"`
	FeeRate         decimal.Decimal `json:"fee_rate"`
}

type GridState struct {
	Mu           sync.RWMutex    `json:"-"`
	Pair         string          `json:"pair"`
	Levels       []GridLevel     `json:"levels"`
	CurrentPrice decimal.Decimal `json:"current_price"`
	IsActive     bool            `json:"is_active"`
	PairInfo     PairConstraint  `json:"pair_info"`
}

func (gs *GridState) GetLevel(index int) *GridLevel {
	gs.Mu.RLock()
	defer gs.Mu.RUnlock()
	for i := range gs.Levels {
		if gs.Levels[i].Index == index {
			return &gs.Levels[i]
		}
	}
	return nil
}

func (gs *GridState) GetLevelByOrderID(orderID string) *GridLevel {
	gs.Mu.RLock()
	defer gs.Mu.RUnlock()
	for i := range gs.Levels {
		if gs.Levels[i].OrderID == orderID {
			return &gs.Levels[i]
		}
	}
	return nil
}

func (gs *GridState) UpdateLevel(index int, fn func(level *GridLevel)) {
	gs.Mu.Lock()
	defer gs.Mu.Unlock()
	for i := range gs.Levels {
		if gs.Levels[i].Index == index {
			fn(&gs.Levels[i])
			return
		}
	}
}

func (gs *GridState) SetCurrentPrice(price decimal.Decimal) {
	gs.Mu.Lock()
	defer gs.Mu.Unlock()
	gs.CurrentPrice = price
}

func (gs *GridState) ActiveBuyLevels() []GridLevel {
	gs.Mu.RLock()
	defer gs.Mu.RUnlock()
	var result []GridLevel
	for _, l := range gs.Levels {
		if l.Side == "buy" && l.Status == "open" {
			result = append(result, l)
		}
	}
	return result
}

func (gs *GridState) ActiveSellLevels() []GridLevel {
	gs.Mu.RLock()
	defer gs.Mu.RUnlock()
	var result []GridLevel
	for _, l := range gs.Levels {
		if l.Side == "sell" && l.Status == "open" {
			result = append(result, l)
		}
	}
	return result
}
