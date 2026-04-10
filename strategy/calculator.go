package strategy

import (
	"fmt"

	"github.com/shopspring/decimal"

	"flows/model"
	"flows/util"
)

type GridCalculation struct {
	Levels        []model.GridLevel
	GridSpacing   decimal.Decimal
	AmountPerGrid decimal.Decimal
	TotalBuyQty   decimal.Decimal
	TotalSellQty  decimal.Decimal
}

func CalculateGrid(
	upper, lower decimal.Decimal,
	count int,
	capital decimal.Decimal,
	currentPrice decimal.Decimal,
	constraint model.PairConstraint,
) (*GridCalculation, error) {
	if count < 2 {
		return nil, fmt.Errorf("grid count harus >= 2, got %d", count)
	}
	if lower.GreaterThanOrEqual(upper) {
		return nil, fmt.Errorf("lower price harus < upper price")
	}
	if currentPrice.LessThan(lower) || currentPrice.GreaterThan(upper) {
		return nil, fmt.Errorf("harga saat ini (%s) di luar range grid [%s, %s]", currentPrice, lower, upper)
	}

	gridCount := decimal.NewFromInt(int64(count))
	spacing := upper.Sub(lower).Div(gridCount)
	spacing = util.RoundToConstraint(spacing, constraint.PricePrecision)

	calc := &GridCalculation{
		GridSpacing:   spacing,
		TotalBuyQty:   decimal.Zero,
		TotalSellQty:  decimal.Zero,
	}

	capitalPerGrid := capital.Div(gridCount)

	for i := 0; i < count+1; i++ {
		price := lower.Add(spacing.Mul(decimal.NewFromInt(int64(i))))
		price = util.RoundToConstraint(price, constraint.PricePrecision)

		amount := capitalPerGrid.Div(price)
		amount = util.RoundToConstraint(amount, constraint.AmountPrecision)

		if amount.LessThan(constraint.MinBaseAmount) {
			continue
		}

		quoteValue := amount.Mul(price)
		if quoteValue.LessThan(constraint.MinQuoteAmount) {
			continue
		}

		var side string
		if price.LessThan(currentPrice) {
			side = "buy"
			calc.TotalBuyQty = calc.TotalBuyQty.Add(amount)
		} else {
			side = "sell"
			calc.TotalSellQty = calc.TotalSellQty.Add(amount)
		}

		level := model.GridLevel{
			Index:  i,
			Price:  price,
			Side:   side,
			Amount: amount,
			Status: "pending",
		}

		calc.Levels = append(calc.Levels, level)
	}

	if len(calc.Levels) == 0 {
		return nil, fmt.Errorf("tidak ada grid level valid, capital terlalu kecil atau constraint terlalu ketat")
	}

	calc.AmountPerGrid = capitalPerGrid.Div(currentPrice)
	calc.AmountPerGrid = util.RoundToConstraint(calc.AmountPerGrid, constraint.AmountPrecision)

	return calc, nil
}

func CalculateAmountPerGrid(
	capital decimal.Decimal,
	count int,
	price decimal.Decimal,
	constraint model.PairConstraint,
) decimal.Decimal {
	gridCount := decimal.NewFromInt(int64(count))
	amount := capital.Div(gridCount).Div(price)
	return util.RoundToConstraint(amount, constraint.AmountPrecision)
}

func ValidateGridLevel(level model.GridLevel, constraint model.PairConstraint) error {
	if level.Amount.LessThan(constraint.MinBaseAmount) {
		return fmt.Errorf("level %d: amount %s < min %s",
			level.Index, level.Amount, constraint.MinBaseAmount)
	}

	quoteValue := level.Amount.Mul(level.Price)
	if quoteValue.LessThan(constraint.MinQuoteAmount) {
		return fmt.Errorf("level %d: quote value %s < min %s",
			level.Index, quoteValue, constraint.MinQuoteAmount)
	}

	return nil
}
