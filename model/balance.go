package model

import "github.com/shopspring/decimal"

type Balance struct {
	Currency  string          `json:"currency"`
	Available decimal.Decimal `json:"available"`
	Locked    decimal.Decimal `json:"locked"`
}

type PortfolioSnapshot struct {
	USDT       Balance         `json:"usdt"`
	BaseAsset  Balance         `json:"base_asset"`
	TotalValue decimal.Decimal `json:"total_value"`
	Timestamp  int64           `json:"timestamp"`
}
