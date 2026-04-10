package model

import "github.com/shopspring/decimal"

type OrderRequest struct {
	Pair        string
	Side        string
	Price       decimal.Decimal
	Amount      decimal.Decimal
	Type        string
	TimeInForce string
}

type OrderResult struct {
	OrderID      string
	Status       string
	FilledAmount decimal.Decimal
	FilledTotal  decimal.Decimal
	Left         decimal.Decimal
	AvgPrice     decimal.Decimal
	Fee          decimal.Decimal
	FeeCurrency  string
}
