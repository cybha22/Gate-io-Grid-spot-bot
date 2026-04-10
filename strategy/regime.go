package strategy

import (
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

func DetectRegime(candles []model.CandleData, currentTime time.Time) model.MarketRegime {
	regime := model.MarketRegime{
		Session: GetCurrentSession(currentTime),
	}

	closes := ExtractCloses(candles)
	if len(closes) < 50 {
		regime.Trend = "neutral"
		regime.Volatility = "medium"
		regime.VolScore = 3
		return regime
	}

	atrPct := CalculateATRPercent(candles, 14)
	regime.VolScore = CalculateVolatilityScore(atrPct)

	switch regime.VolScore {
	case 1:
		regime.Volatility = "very_low"
	case 2:
		regime.Volatility = "low"
	case 3:
		regime.Volatility = "medium"
	case 4:
		regime.Volatility = "high"
	default:
		regime.Volatility = "extreme"
	}

	ema9 := CalculateEMA(closes, 9)
	ema21 := CalculateEMA(closes, 21)
	adxResult := CalculateADX(candles, 14)

	regime.TrendStrength = adxResult.ADX

	last := len(closes) - 1
	if last < 0 {
		regime.Trend = "neutral"
		return regime
	}

	e9 := ema9[last]
	e21 := ema21[last]

	if adxResult.ADX.LessThan(decimal.NewFromInt(25)) {
		regime.Trend = "neutral"
	} else if e9.GreaterThan(e21) && adxResult.PlusDI.GreaterThan(adxResult.MinusDI) {
		regime.Trend = "bullish"
	} else if e9.LessThan(e21) && adxResult.MinusDI.GreaterThan(adxResult.PlusDI) {
		regime.Trend = "bearish"
	} else {
		regime.Trend = "neutral"
	}

	return regime
}

func CalculateCapitalAllocation(regime model.MarketRegime, totalCapital decimal.Decimal) decimal.Decimal {
	var pct decimal.Decimal

	switch regime.Volatility {
	case "extreme":
		return decimal.Zero
	case "high":
		pct = decimal.NewFromFloat(0.50)
	case "medium":
		pct = decimal.NewFromFloat(0.65)
	case "low":
		pct = decimal.NewFromFloat(0.80)
	case "very_low":
		pct = decimal.NewFromFloat(0.90)
	default:
		pct = decimal.NewFromFloat(0.65)
	}

	switch regime.Trend {
	case "bullish":
		pct = pct.Mul(decimal.NewFromFloat(1.1))
	case "bearish":
		pct = pct.Mul(decimal.NewFromFloat(0.6))
	}

	if pct.GreaterThan(decimal.NewFromFloat(0.90)) {
		pct = decimal.NewFromFloat(0.90)
	}

	return totalCapital.Mul(pct)
}

func CalculateDynamicGridParams(regime model.MarketRegime) (spacing decimal.Decimal, gridCount int) {
	switch regime.VolScore {
	case 1:
		return decimal.NewFromFloat(0.003), 12
	case 2:
		return decimal.NewFromFloat(0.005), 10
	case 3:
		return decimal.NewFromFloat(0.008), 8
	case 4:
		return decimal.NewFromFloat(0.012), 6
	default:
		return decimal.Zero, 0
	}
}
