package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type MarketSignal struct {
	Type       string          `json:"type"`
	Confidence decimal.Decimal `json:"confidence"`
	Source     string          `json:"source"`
	Indicators map[string]decimal.Decimal `json:"indicators"`
	Timestamp  time.Time       `json:"timestamp"`
}

type MarketRegime struct {
	Trend         string          `json:"trend"`
	Volatility    string          `json:"volatility"`
	VolScore      int             `json:"vol_score"`
	TrendStrength decimal.Decimal `json:"trend_strength"`
	Session       string          `json:"session"`
}

type CompositeScore struct {
	TrendScore      decimal.Decimal `json:"trend_score"`
	MomentumScore   decimal.Decimal `json:"momentum_score"`
	VolatilityScore decimal.Decimal `json:"volatility_score"`
	VolumeScore     decimal.Decimal `json:"volume_score"`
	SessionScore    decimal.Decimal `json:"session_score"`
	RiskScore       decimal.Decimal `json:"risk_score"`
	TotalCIS        decimal.Decimal `json:"total_cis"`
}

type CandleData struct {
	Timestamp int64
	Open      decimal.Decimal
	High      decimal.Decimal
	Low       decimal.Decimal
	Close     decimal.Decimal
	Volume    decimal.Decimal
}

type BollingerResult struct {
	Upper  decimal.Decimal
	Middle decimal.Decimal
	Lower  decimal.Decimal
	Width  decimal.Decimal
}

type MACDResult struct {
	MACD      decimal.Decimal
	Signal    decimal.Decimal
	Histogram decimal.Decimal
}

type ADXResult struct {
	ADX      decimal.Decimal
	PlusDI   decimal.Decimal
	MinusDI  decimal.Decimal
}
