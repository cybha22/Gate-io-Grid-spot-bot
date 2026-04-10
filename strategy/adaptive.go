package strategy

import "github.com/shopspring/decimal"

func AdjustSpacingByVolatility(baseSpacing, volatilityFactor, currentATR decimal.Decimal) decimal.Decimal {
	if currentATR.IsZero() || volatilityFactor.IsZero() {
		return baseSpacing
	}
	adjusted := baseSpacing.Mul(decimal.NewFromInt(1).Add(currentATR.Mul(volatilityFactor)))
	return adjusted
}

func ShouldExpandGrid(currentPrice, upperBound, lowerBound decimal.Decimal, threshold decimal.Decimal) bool {
	totalRange := upperBound.Sub(lowerBound)
	if totalRange.IsZero() {
		return false
	}

	distToUpper := upperBound.Sub(currentPrice)
	distToLower := currentPrice.Sub(lowerBound)

	upperPct := distToUpper.Div(totalRange).Mul(decimal.NewFromInt(100))
	lowerPct := distToLower.Div(totalRange).Mul(decimal.NewFromInt(100))

	return upperPct.LessThan(threshold) || lowerPct.LessThan(threshold)
}

func RecalculateRiskExposure(capital, riskPct, drawdown decimal.Decimal) decimal.Decimal {
	if drawdown.IsZero() {
		return capital
	}

	riskRatio := riskPct.Div(decimal.NewFromInt(100))
	drawdownRatio := drawdown.Div(decimal.NewFromInt(100))

	reductionFactor := decimal.NewFromInt(1).Sub(drawdownRatio.Div(riskRatio))
	if reductionFactor.LessThan(decimal.NewFromFloat(0.1)) {
		reductionFactor = decimal.NewFromFloat(0.1)
	}

	return capital.Mul(reductionFactor)
}
