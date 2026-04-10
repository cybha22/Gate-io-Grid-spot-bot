package model

import "github.com/shopspring/decimal"

type PnLReport struct {
	Pair             string          `json:"pair"`
	TotalProfit      decimal.Decimal `json:"total_profit"`
	RealizedProfit   decimal.Decimal `json:"realized_profit"`
	UnrealizedProfit decimal.Decimal `json:"unrealized_profit"`
	TotalFees        decimal.Decimal `json:"total_fees"`
	NetProfit        decimal.Decimal `json:"net_profit"`
	TotalTrades      int             `json:"total_trades"`
	WinTrades        int             `json:"win_trades"`
	LossTrades       int             `json:"loss_trades"`
	ROI              decimal.Decimal `json:"roi"`
	MaxDrawdown      decimal.Decimal `json:"max_drawdown"`
	StartedAt        int64           `json:"started_at"`
	LastUpdated      int64           `json:"last_updated"`
}
