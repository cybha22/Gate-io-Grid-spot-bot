package strategy

import (
	"math"

	"github.com/shopspring/decimal"

	"flows/model"
)

func CalculateRSI(closes []decimal.Decimal, period int) decimal.Decimal {
	if len(closes) <= period {
		return decimal.NewFromInt(50)
	}

	var avgGain, avgLoss decimal.Decimal
	for i := 1; i <= period; i++ {
		change := closes[i].Sub(closes[i-1])
		if change.GreaterThan(decimal.Zero) {
			avgGain = avgGain.Add(change)
		} else {
			avgLoss = avgLoss.Add(change.Abs())
		}
	}

	periodDec := decimal.NewFromInt(int64(period))
	avgGain = avgGain.Div(periodDec)
	avgLoss = avgLoss.Div(periodDec)

	for i := period + 1; i < len(closes); i++ {
		change := closes[i].Sub(closes[i-1])
		if change.GreaterThan(decimal.Zero) {
			avgGain = avgGain.Mul(periodDec.Sub(decimal.NewFromInt(1))).Add(change).Div(periodDec)
			avgLoss = avgLoss.Mul(periodDec.Sub(decimal.NewFromInt(1))).Div(periodDec)
		} else {
			avgGain = avgGain.Mul(periodDec.Sub(decimal.NewFromInt(1))).Div(periodDec)
			avgLoss = avgLoss.Mul(periodDec.Sub(decimal.NewFromInt(1))).Add(change.Abs()).Div(periodDec)
		}
	}

	if avgLoss.IsZero() {
		return decimal.NewFromInt(100)
	}

	rs := avgGain.Div(avgLoss)
	rsi := decimal.NewFromInt(100).Sub(decimal.NewFromInt(100).Div(decimal.NewFromInt(1).Add(rs)))
	return rsi
}

func CalculateEMA(closes []decimal.Decimal, period int) []decimal.Decimal {
	if len(closes) == 0 {
		return nil
	}

	ema := make([]decimal.Decimal, len(closes))
	multiplier := decimal.NewFromFloat(2.0 / float64(period+1))

	ema[0] = closes[0]
	for i := 1; i < len(closes); i++ {
		ema[i] = closes[i].Sub(ema[i-1]).Mul(multiplier).Add(ema[i-1])
	}
	return ema
}

func CalculateSMA(closes []decimal.Decimal, period int) []decimal.Decimal {
	if len(closes) < period {
		return nil
	}

	sma := make([]decimal.Decimal, len(closes))
	periodDec := decimal.NewFromInt(int64(period))

	var sum decimal.Decimal
	for i := 0; i < period; i++ {
		sum = sum.Add(closes[i])
	}
	sma[period-1] = sum.Div(periodDec)

	for i := period; i < len(closes); i++ {
		sum = sum.Add(closes[i]).Sub(closes[i-period])
		sma[i] = sum.Div(periodDec)
	}
	return sma
}

func CalculateBollingerBands(closes []decimal.Decimal, period int, stddevMult float64) model.BollingerResult {
	if len(closes) < period {
		return model.BollingerResult{}
	}

	sma := CalculateSMA(closes, period)
	if sma == nil {
		return model.BollingerResult{}
	}

	middle := sma[len(sma)-1]

	var sumSqDiff float64
	for i := len(closes) - period; i < len(closes); i++ {
		diff := closes[i].Sub(middle)
		diffF, _ := diff.Float64()
		sumSqDiff += diffF * diffF
	}
	stddev := math.Sqrt(sumSqDiff / float64(period))
	stddevDec := decimal.NewFromFloat(stddev)
	multDec := decimal.NewFromFloat(stddevMult)

	upper := middle.Add(stddevDec.Mul(multDec))
	lower := middle.Sub(stddevDec.Mul(multDec))
	width := decimal.Zero
	if !middle.IsZero() {
		width = upper.Sub(lower).Div(middle).Mul(decimal.NewFromInt(100))
	}

	return model.BollingerResult{
		Upper:  upper,
		Middle: middle,
		Lower:  lower,
		Width:  width,
	}
}

func CalculateATR(candles []model.CandleData, period int) decimal.Decimal {
	if len(candles) <= period {
		return decimal.Zero
	}

	trs := make([]decimal.Decimal, len(candles))
	trs[0] = candles[0].High.Sub(candles[0].Low)

	for i := 1; i < len(candles); i++ {
		hl := candles[i].High.Sub(candles[i].Low)
		hc := candles[i].High.Sub(candles[i-1].Close).Abs()
		lc := candles[i].Low.Sub(candles[i-1].Close).Abs()

		tr := hl
		if hc.GreaterThan(tr) {
			tr = hc
		}
		if lc.GreaterThan(tr) {
			tr = lc
		}
		trs[i] = tr
	}

	periodDec := decimal.NewFromInt(int64(period))
	var atr decimal.Decimal
	for i := 0; i < period; i++ {
		atr = atr.Add(trs[i])
	}
	atr = atr.Div(periodDec)

	for i := period; i < len(trs); i++ {
		atr = atr.Mul(periodDec.Sub(decimal.NewFromInt(1))).Add(trs[i]).Div(periodDec)
	}

	return atr
}

func CalculateATRPercent(candles []model.CandleData, period int) decimal.Decimal {
	if len(candles) == 0 {
		return decimal.Zero
	}
	atr := CalculateATR(candles, period)
	currentPrice := candles[len(candles)-1].Close
	if currentPrice.IsZero() {
		return decimal.Zero
	}
	return atr.Div(currentPrice).Mul(decimal.NewFromInt(100))
}

func CalculateMACD(closes []decimal.Decimal, fastPeriod, slowPeriod, signalPeriod int) model.MACDResult {
	if len(closes) < slowPeriod {
		return model.MACDResult{}
	}

	fastEMA := CalculateEMA(closes, fastPeriod)
	slowEMA := CalculateEMA(closes, slowPeriod)

	macdLine := make([]decimal.Decimal, len(closes))
	for i := range closes {
		macdLine[i] = fastEMA[i].Sub(slowEMA[i])
	}

	signalLine := CalculateEMA(macdLine, signalPeriod)

	last := len(closes) - 1
	return model.MACDResult{
		MACD:      macdLine[last],
		Signal:    signalLine[last],
		Histogram: macdLine[last].Sub(signalLine[last]),
	}
}

func CalculateADX(candles []model.CandleData, period int) model.ADXResult {
	if len(candles) <= period*2 {
		return model.ADXResult{}
	}

	plusDM := make([]decimal.Decimal, len(candles))
	minusDM := make([]decimal.Decimal, len(candles))
	tr := make([]decimal.Decimal, len(candles))

	for i := 1; i < len(candles); i++ {
		upMove := candles[i].High.Sub(candles[i-1].High)
		downMove := candles[i-1].Low.Sub(candles[i].Low)

		if upMove.GreaterThan(downMove) && upMove.GreaterThan(decimal.Zero) {
			plusDM[i] = upMove
		}
		if downMove.GreaterThan(upMove) && downMove.GreaterThan(decimal.Zero) {
			minusDM[i] = downMove
		}

		hl := candles[i].High.Sub(candles[i].Low)
		hc := candles[i].High.Sub(candles[i-1].Close).Abs()
		lc := candles[i].Low.Sub(candles[i-1].Close).Abs()
		tr[i] = hl
		if hc.GreaterThan(tr[i]) {
			tr[i] = hc
		}
		if lc.GreaterThan(tr[i]) {
			tr[i] = lc
		}
	}

	periodDec := decimal.NewFromInt(int64(period))
	var smoothTR, smoothPlusDM, smoothMinusDM decimal.Decimal

	for i := 1; i <= period; i++ {
		smoothTR = smoothTR.Add(tr[i])
		smoothPlusDM = smoothPlusDM.Add(plusDM[i])
		smoothMinusDM = smoothMinusDM.Add(minusDM[i])
	}

	dx := make([]decimal.Decimal, 0)
	for i := period + 1; i < len(candles); i++ {
		smoothTR = smoothTR.Sub(smoothTR.Div(periodDec)).Add(tr[i])
		smoothPlusDM = smoothPlusDM.Sub(smoothPlusDM.Div(periodDec)).Add(plusDM[i])
		smoothMinusDM = smoothMinusDM.Sub(smoothMinusDM.Div(periodDec)).Add(minusDM[i])

		if smoothTR.IsZero() {
			continue
		}

		pdi := smoothPlusDM.Div(smoothTR).Mul(decimal.NewFromInt(100))
		mdi := smoothMinusDM.Div(smoothTR).Mul(decimal.NewFromInt(100))

		diSum := pdi.Add(mdi)
		if diSum.IsZero() {
			continue
		}

		dxVal := pdi.Sub(mdi).Abs().Div(diSum).Mul(decimal.NewFromInt(100))
		dx = append(dx, dxVal)
	}

	if len(dx) < period {
		return model.ADXResult{}
	}

	var adx decimal.Decimal
	for i := 0; i < period; i++ {
		adx = adx.Add(dx[i])
	}
	adx = adx.Div(periodDec)

	for i := period; i < len(dx); i++ {
		adx = adx.Mul(periodDec.Sub(decimal.NewFromInt(1))).Add(dx[i]).Div(periodDec)
	}

	last := len(candles) - 1
	lastTR := smoothTR
	var lastPDI, lastMDI decimal.Decimal
	if !lastTR.IsZero() {
		lastPDI = smoothPlusDM.Div(lastTR).Mul(decimal.NewFromInt(100))
		lastMDI = smoothMinusDM.Div(lastTR).Mul(decimal.NewFromInt(100))
	}
	_ = last

	return model.ADXResult{ADX: adx, PlusDI: lastPDI, MinusDI: lastMDI}
}

func CalculateVWAP(candles []model.CandleData) decimal.Decimal {
	var cumTPV, cumVol decimal.Decimal
	for _, c := range candles {
		tp := c.High.Add(c.Low).Add(c.Close).Div(decimal.NewFromInt(3))
		cumTPV = cumTPV.Add(tp.Mul(c.Volume))
		cumVol = cumVol.Add(c.Volume)
	}
	if cumVol.IsZero() {
		return decimal.Zero
	}
	return cumTPV.Div(cumVol)
}

func CalculateOBV(candles []model.CandleData) []decimal.Decimal {
	if len(candles) == 0 {
		return nil
	}
	obv := make([]decimal.Decimal, len(candles))
	obv[0] = candles[0].Volume
	for i := 1; i < len(candles); i++ {
		if candles[i].Close.GreaterThan(candles[i-1].Close) {
			obv[i] = obv[i-1].Add(candles[i].Volume)
		} else if candles[i].Close.LessThan(candles[i-1].Close) {
			obv[i] = obv[i-1].Sub(candles[i].Volume)
		} else {
			obv[i] = obv[i-1]
		}
	}
	return obv
}

func CalculateZScore(closes []decimal.Decimal, period int) decimal.Decimal {
	if len(closes) < period {
		return decimal.Zero
	}

	recent := closes[len(closes)-period:]
	sma := decimal.Zero
	for _, c := range recent {
		sma = sma.Add(c)
	}
	sma = sma.Div(decimal.NewFromInt(int64(period)))

	var sumSqDiff float64
	for _, c := range recent {
		diff, _ := c.Sub(sma).Float64()
		sumSqDiff += diff * diff
	}
	stddev := math.Sqrt(sumSqDiff / float64(period))

	if stddev == 0 {
		return decimal.Zero
	}

	current := closes[len(closes)-1]
	z, _ := current.Sub(sma).Float64()
	return decimal.NewFromFloat(z / stddev)
}

func CalculateVolatilityScore(atrPct decimal.Decimal) int {
	atrF, _ := atrPct.Float64()
	switch {
	case atrF < 1.0:
		return 1
	case atrF < 2.0:
		return 2
	case atrF < 3.5:
		return 3
	case atrF < 5.0:
		return 4
	default:
		return 5
	}
}

func ParseCandlesticks(raw [][]string) []model.CandleData {
	candles := make([]model.CandleData, 0, len(raw))
	for _, r := range raw {
		if len(r) < 6 {
			continue
		}
		ts, _ := decimal.NewFromString(r[0])
		vol, _ := decimal.NewFromString(r[1])
		cl, _ := decimal.NewFromString(r[2])
		hi, _ := decimal.NewFromString(r[3])
		lo, _ := decimal.NewFromString(r[4])
		op, _ := decimal.NewFromString(r[5])

		candles = append(candles, model.CandleData{
			Timestamp: ts.IntPart(),
			Open:      op,
			High:      hi,
			Low:       lo,
			Close:     cl,
			Volume:    vol,
		})
	}
	return candles
}

func ExtractCloses(candles []model.CandleData) []decimal.Decimal {
	closes := make([]decimal.Decimal, len(candles))
	for i, c := range candles {
		closes[i] = c.Close
	}
	return closes
}
