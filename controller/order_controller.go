package controller

import (
	"log"
	"time"

	"github.com/shopspring/decimal"

	gatews "github.com/gateio/gatews/go"

	"flows/model"
	"flows/util"
)

func (c *GridBot) ExecuteBuy(pair string, level *model.GridLevel) error {
	grid := c.grids[pair]
	amount := util.RoundToConstraint(level.Amount, grid.PairInfo.AmountPrecision)
	price := util.RoundToConstraint(level.Price, grid.PairInfo.PricePrecision)

	result, err := c.rest.CreateLimitOrder(pair, "buy", amount, price)
	if err != nil {
		return c.handleOrderError(err, pair, level)
	}

	grid.UpdateLevel(level.Index, func(l *model.GridLevel) {
		l.OrderID = result.Id
		l.Status = "open"
	})

	log.Printf("buy order terpasang %s: id=%s, %s @ %s", pair, result.Id, amount, price)
	return nil
}

func (c *GridBot) ExecuteSell(pair string, level *model.GridLevel) error {
	grid := c.grids[pair]
	amount := util.RoundToConstraint(level.Amount, grid.PairInfo.AmountPrecision)
	price := util.RoundToConstraint(level.Price, grid.PairInfo.PricePrecision)

	result, err := c.rest.CreateLimitOrder(pair, "sell", amount, price)
	if err != nil {
		return c.handleOrderError(err, pair, level)
	}

	grid.UpdateLevel(level.Index, func(l *model.GridLevel) {
		l.OrderID = result.Id
		l.Status = "open"
	})

	log.Printf("sell order terpasang %s: id=%s, %s @ %s", pair, result.Id, amount, price)
	return nil
}

func (c *GridBot) HandlePartialFill(order *model.OrderResult, level *model.GridLevel) error {
	if order.Left.IsZero() {
		level.Status = "filled"
		level.Filled = order.FilledAmount
		return nil
	}

	level.Filled = order.FilledAmount
	return nil
}

func (c *GridBot) UpdateGridAfterSell(pair string, level *model.GridLevel) error {
	grid := c.grids[pair]

	newBuyPrice := level.Price.Sub(grid.Levels[0].Price.Sub(grid.Levels[0].Price).Abs())
	if len(grid.Levels) > 1 {
		spacing := grid.Levels[1].Price.Sub(grid.Levels[0].Price).Abs()
		newBuyPrice = level.Price.Sub(spacing)
	}

	newBuyPrice = util.RoundToConstraint(newBuyPrice, grid.PairInfo.PricePrecision)
	if newBuyPrice.LessThan(c.cfg.LowerPrice) {
		log.Printf("skip buy: harga %s di bawah lower bound", newBuyPrice)
		return nil
	}

	newAmount := level.Filled
	if newAmount.IsZero() {
		newAmount = level.Amount
	}
	newAmount = util.RoundToConstraint(newAmount, grid.PairInfo.AmountPrecision)

	newLevel := &model.GridLevel{
		Index:  level.Index,
		Price:  newBuyPrice,
		Side:   "buy",
		Amount: newAmount,
		Status: "pending",
	}

	if err := c.ExecuteBuy(pair, newLevel); err != nil {
		return err
	}

	profit := level.Price.Sub(newBuyPrice).Mul(newAmount)
	fee := newAmount.Mul(level.Price).Mul(c.cfg.RoundtripFee)
	netProfit := profit.Sub(fee)

	log.Printf("sell terisi → buy baru: profit=%s, fee=%s (roundtrip 0.2%%), net=%s", profit, fee, netProfit)

	return nil
}

func (c *GridBot) UpdateGridAfterBuy(pair string, level *model.GridLevel) error {
	grid := c.grids[pair]

	var newSellPrice decimal.Decimal
	if len(grid.Levels) > 1 {
		spacing := grid.Levels[1].Price.Sub(grid.Levels[0].Price).Abs()
		newSellPrice = level.Price.Add(spacing)
	} else {
		newSellPrice = level.Price
	}

	newSellPrice = util.RoundToConstraint(newSellPrice, grid.PairInfo.PricePrecision)
	if newSellPrice.GreaterThan(c.cfg.UpperPrice) {
		log.Printf("skip sell: harga %s di atas upper bound", newSellPrice)
		return nil
	}

	newAmount := level.Filled
	if newAmount.IsZero() {
		newAmount = level.Amount
	}
	newAmount = util.RoundToConstraint(newAmount, grid.PairInfo.AmountPrecision)

	newLevel := &model.GridLevel{
		Index:  level.Index,
		Price:  newSellPrice,
		Side:   "sell",
		Amount: newAmount,
		Status: "pending",
	}

	return c.ExecuteSell(pair, newLevel)
}

func (c *GridBot) handleOrderError(err error, pair string, level *model.GridLevel) error {
	label, action := util.ClassifyGateError(err)

	switch action {
	case util.ActionSkip:
		log.Printf("skip level %d %s: [%s] %s", level.Index, pair, label, util.FormatGateError(err))
		return nil

	case util.ActionReduceQty:
		log.Printf("reducing qty level %d %s: [%s]", level.Index, pair, label)
		level.Amount = level.Amount.Mul(decimal.NewFromFloat(0.9))
		level.Amount = util.RoundToConstraint(level.Amount, c.grids[pair].PairInfo.AmountPrecision)

		if level.Side == "buy" {
			return c.ExecuteBuy(pair, level)
		}
		return c.ExecuteSell(pair, level)

	case util.ActionSync:
		log.Printf("sync required level %d %s: [%s]", level.Index, pair, label)
		c.grids[pair].UpdateLevel(level.Index, func(l *model.GridLevel) {
			l.Status = "sync_needed"
		})
		return nil

	case util.ActionFatal:
		log.Printf("fatal error level %d %s: %s", level.Index, pair, util.FormatGateError(err))
		return err

	default:
		log.Printf("retryable error level %d %s: %s", level.Index, pair, util.FormatGateError(err))
		return err
	}
}

func (c *GridBot) recordTradeFromWS(orderMsg gatews.SpotOrderMsg, gridIndex int) model.TradeRecord {
	trade := model.TradeRecord{
		OrderID:     orderMsg.Id,
		Pair:        orderMsg.CurrencyPair,
		Side:        orderMsg.Side,
		Price:       util.ParseDecimal(orderMsg.Price),
		Amount:      util.ParseDecimal(orderMsg.Amount),
		Fee:         util.ParseDecimal(orderMsg.Fee),
		FeeCurrency: orderMsg.FeeCurrency,
		Timestamp:   time.Now(),
		GridIndex:   gridIndex,
	}

	c.RecordTrade(trade)
	return trade
}
