package util

import "github.com/shopspring/decimal"

func FormatPrice(price decimal.Decimal, precision int32) string {
	return price.StringFixed(precision)
}

func FormatAmount(amount decimal.Decimal, precision int32) string {
	return amount.StringFixed(precision)
}

func ParseDecimal(s string) decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func DecimalToString(d decimal.Decimal) string {
	return d.String()
}

func RoundDown(d decimal.Decimal, precision int32) decimal.Decimal {
	multiplier := decimal.New(1, precision)
	return d.Mul(multiplier).Floor().Div(multiplier)
}

func RoundToConstraint(value decimal.Decimal, precision int32) decimal.Decimal {
	return RoundDown(value, precision)
}
