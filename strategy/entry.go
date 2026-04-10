package strategy

import (
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

func EvaluateEntry(candles []model.CandleData, regime model.MarketRegime) model.MarketSignal {
	signal := model.MarketSignal{
		Source:     "smart_entry",
		Timestamp:  time.Now(),
		Indicators: make(map[string]decimal.Decimal),
	}

	if len(candles) < 50 {
		signal.Type = "wait"
		signal.Confidence = decimal.Zero
		return signal
	}

	closes := ExtractCloses(candles)
	rsi := CalculateRSI(closes, 14)
	ema20 := CalculateEMA(closes, 20)
	ema50 := CalculateEMA(closes, 50)
	bb := CalculateBollingerBands(closes, 20, 2.0)
	atrPct := CalculateATRPercent(candles, 14)
	macd := CalculateMACD(closes, 12, 26, 9)

	last := len(closes) - 1
	currentPrice := closes[last]

	signal.Indicators["rsi"] = rsi
	signal.Indicators["ema20"] = ema20[last]
	signal.Indicators["ema50"] = ema50[last]
	signal.Indicators["bb_upper"] = bb.Upper
	signal.Indicators["bb_lower"] = bb.Lower
	signal.Indicators["bb_width"] = bb.Width
	signal.Indicators["atr_pct"] = atrPct
	signal.Indicators["macd_hist"] = macd.Histogram
	signal.Indicators["price"] = currentPrice

	if regime.Volatility == "extreme" {
		signal.Type = "wait"
		signal.Confidence = decimal.Zero
		return signal
	}

	var score decimal.Decimal
	maxScore := decimal.NewFromInt(100)

	if rsi.LessThan(decimal.NewFromInt(35)) {
		score = score.Add(decimal.NewFromInt(25))
	} else if rsi.LessThan(decimal.NewFromInt(45)) {
		score = score.Add(decimal.NewFromInt(15))
	} else if rsi.GreaterThan(decimal.NewFromInt(70)) {
		score = score.Sub(decimal.NewFromInt(20))
	}

	if currentPrice.GreaterThan(ema50[last]) {
		score = score.Add(decimal.NewFromInt(20))
	} else {
		score = score.Sub(decimal.NewFromInt(10))
	}

	if currentPrice.LessThanOrEqual(bb.Lower.Mul(decimal.NewFromFloat(1.01))) {
		score = score.Add(decimal.NewFromInt(20))
	} else if currentPrice.GreaterThanOrEqual(bb.Upper.Mul(decimal.NewFromFloat(0.99))) {
		score = score.Sub(decimal.NewFromInt(15))
	}

	if macd.Histogram.GreaterThan(decimal.Zero) {
		score = score.Add(decimal.NewFromInt(15))
	} else {
		score = score.Sub(decimal.NewFromInt(5))
	}

	if regime.Trend == "bullish" {
		score = score.Add(decimal.NewFromInt(15))
	} else if regime.Trend == "bearish" {
		score = score.Sub(decimal.NewFromInt(15))
	}

	volScore := CalculateVolatilityScore(atrPct)
	if volScore >= 1 && volScore <= 3 {
		score = score.Add(decimal.NewFromInt(5))
	} else if volScore == 4 {
		score = score.Sub(decimal.NewFromInt(10))
	}

	if score.LessThan(decimal.Zero) {
		score = decimal.Zero
	}
	if score.GreaterThan(maxScore) {
		score = maxScore
	}

	signal.Confidence = score

	switch {
	case score.GreaterThanOrEqual(decimal.NewFromInt(75)):
		signal.Type = "strong_buy"
	case score.GreaterThanOrEqual(decimal.NewFromInt(55)):
		signal.Type = "buy"
	case score.GreaterThanOrEqual(decimal.NewFromInt(35)):
		signal.Type = "neutral"
	case score.GreaterThanOrEqual(decimal.NewFromInt(20)):
		signal.Type = "wait"
	default:
		signal.Type = "sell"
	}

	return signal
}

func ComputeCIS(
	candles1H []model.CandleData,
	drawdownPct decimal.Decimal,
	winRate decimal.Decimal,
) model.CompositeScore {
	cis := model.CompositeScore{}

	if len(candles1H) < 50 {
		cis.TotalCIS = decimal.NewFromInt(50)
		return cis
	}

	closes := ExtractCloses(candles1H)
	rsi := CalculateRSI(closes, 14)
	adx := CalculateADX(candles1H, 14)
	macd := CalculateMACD(closes, 12, 26, 9)
	atrPct := CalculateATRPercent(candles1H, 14)

	if rsi.LessThan(decimal.NewFromInt(40)) {
		cis.MomentumScore = decimal.NewFromInt(80)
	} else if rsi.GreaterThan(decimal.NewFromInt(60)) {
		cis.MomentumScore = decimal.NewFromInt(20)
	} else {
		cis.MomentumScore = decimal.NewFromInt(50)
	}

	if adx.ADX.GreaterThan(decimal.NewFromInt(25)) && adx.PlusDI.GreaterThan(adx.MinusDI) {
		cis.TrendScore = decimal.NewFromInt(80)
	} else if adx.ADX.GreaterThan(decimal.NewFromInt(25)) && adx.MinusDI.GreaterThan(adx.PlusDI) {
		cis.TrendScore = decimal.NewFromInt(20)
	} else {
		cis.TrendScore = decimal.NewFromInt(50)
	}

	volScore := CalculateVolatilityScore(atrPct)
	switch volScore {
	case 1, 2:
		cis.VolatilityScore = decimal.NewFromInt(75)
	case 3:
		cis.VolatilityScore = decimal.NewFromInt(60)
	case 4:
		cis.VolatilityScore = decimal.NewFromInt(30)
	default:
		cis.VolatilityScore = decimal.NewFromInt(0)
	}

	if macd.Histogram.GreaterThan(decimal.Zero) {
		cis.VolumeScore = decimal.NewFromInt(70)
	} else {
		cis.VolumeScore = decimal.NewFromInt(30)
	}

	session := GetCurrentSession(time.Now())
	switch session {
	case "overlap":
		cis.SessionScore = decimal.NewFromInt(90)
	case "london", "ny":
		cis.SessionScore = decimal.NewFromInt(70)
	case "asia":
		cis.SessionScore = decimal.NewFromInt(50)
	default:
		cis.SessionScore = decimal.NewFromInt(20)
	}

	if drawdownPct.LessThan(decimal.NewFromInt(2)) && winRate.GreaterThan(decimal.NewFromInt(50)) {
		cis.RiskScore = decimal.NewFromInt(80)
	} else if drawdownPct.LessThan(decimal.NewFromInt(5)) {
		cis.RiskScore = decimal.NewFromInt(50)
	} else {
		cis.RiskScore = decimal.NewFromInt(20)
	}

	cis.TotalCIS = cis.TrendScore.Mul(decimal.NewFromFloat(0.20)).
		Add(cis.MomentumScore.Mul(decimal.NewFromFloat(0.20))).
		Add(cis.VolatilityScore.Mul(decimal.NewFromFloat(0.15))).
		Add(cis.VolumeScore.Mul(decimal.NewFromFloat(0.15))).
		Add(cis.SessionScore.Mul(decimal.NewFromFloat(0.10))).
		Add(cis.RiskScore.Mul(decimal.NewFromFloat(0.20)))

	return cis
}
