package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type TradeRecord struct {
	OrderID     string          `json:"order_id"`
	Pair        string          `json:"pair"`
	Side        string          `json:"side"`
	Price       decimal.Decimal `json:"price"`
	Amount      decimal.Decimal `json:"amount"`
	Fee         decimal.Decimal `json:"fee"`
	FeeCurrency string          `json:"fee_currency"`
	Timestamp   time.Time       `json:"timestamp"`
	GridIndex   int             `json:"grid_index"`
}
