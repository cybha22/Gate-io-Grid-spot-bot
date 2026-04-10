package controller

import (
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

func (c *GridBot) RecordTrade(trade model.TradeRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.state.Trades = append(c.state.Trades, trade)

	pnl, exists := c.state.PnL[trade.Pair]
	if !exists {
		pnl = &model.PnLReport{
			Pair:      trade.Pair,
			StartedAt: time.Now().Unix(),
		}
		c.state.PnL[trade.Pair] = pnl
	}

	pnl.TotalTrades++
	pnl.TotalFees = pnl.TotalFees.Add(trade.Fee.Abs())
	pnl.LastUpdated = time.Now().Unix()

	if trade.Side == "sell" {
		buyPrice := c.findMatchingBuyPrice(trade.Pair, trade.GridIndex)
		if !buyPrice.IsZero() {
			profit := trade.Price.Sub(buyPrice).Mul(trade.Amount)
			pnl.RealizedProfit = pnl.RealizedProfit.Add(profit)

			if profit.GreaterThan(decimal.Zero) {
				pnl.WinTrades++
			} else {
				pnl.LossTrades++
			}
		}
	}

	pnl.NetProfit = pnl.RealizedProfit.Sub(pnl.TotalFees)
	pnl.TotalProfit = pnl.NetProfit.Add(pnl.UnrealizedProfit)

	if c.cfg.CapitalUSDT.GreaterThan(decimal.Zero) {
		pnl.ROI = pnl.NetProfit.Div(c.cfg.CapitalUSDT).Mul(decimal.NewFromInt(100))
	}

	drawdown := c.calculateDrawdown(trade.Pair)
	if drawdown.GreaterThan(pnl.MaxDrawdown) {
		pnl.MaxDrawdown = drawdown
	}
}

func (c *GridBot) CalculatePnL() *model.PnLReport {
	c.mu.RLock()
	defer c.mu.RUnlock()

	aggregate := &model.PnLReport{
		StartedAt:   time.Now().Unix(),
		LastUpdated: time.Now().Unix(),
	}

	for _, pnl := range c.state.PnL {
		aggregate.TotalProfit = aggregate.TotalProfit.Add(pnl.TotalProfit)
		aggregate.RealizedProfit = aggregate.RealizedProfit.Add(pnl.RealizedProfit)
		aggregate.UnrealizedProfit = aggregate.UnrealizedProfit.Add(pnl.UnrealizedProfit)
		aggregate.TotalFees = aggregate.TotalFees.Add(pnl.TotalFees)
		aggregate.NetProfit = aggregate.NetProfit.Add(pnl.NetProfit)
		aggregate.TotalTrades += pnl.TotalTrades
		aggregate.WinTrades += pnl.WinTrades
		aggregate.LossTrades += pnl.LossTrades

		if pnl.MaxDrawdown.GreaterThan(aggregate.MaxDrawdown) {
			aggregate.MaxDrawdown = pnl.MaxDrawdown
		}
		if pnl.StartedAt < aggregate.StartedAt {
			aggregate.StartedAt = pnl.StartedAt
		}
	}

	if c.cfg.CapitalUSDT.GreaterThan(decimal.Zero) {
		aggregate.ROI = aggregate.NetProfit.Div(c.cfg.CapitalUSDT).Mul(decimal.NewFromInt(100))
	}

	return aggregate
}

func (c *GridBot) GetPnLByPair(pair string) *model.PnLReport {
	c.mu.RLock()
	defer c.mu.RUnlock()

	pnl, exists := c.state.PnL[pair]
	if !exists {
		return &model.PnLReport{Pair: pair}
	}
	return pnl
}

func (c *GridBot) findMatchingBuyPrice(pair string, gridIndex int) decimal.Decimal {
	for i := len(c.state.Trades) - 1; i >= 0; i-- {
		t := c.state.Trades[i]
		if t.Pair == pair && t.GridIndex == gridIndex && t.Side == "buy" {
			return t.Price
		}
	}
	return decimal.Zero
}

func (c *GridBot) calculateDrawdown(pair string) decimal.Decimal {
	pnl, exists := c.state.PnL[pair]
	if !exists {
		return decimal.Zero
	}

	if pnl.RealizedProfit.IsZero() && pnl.UnrealizedProfit.IsZero() {
		return decimal.Zero
	}

	totalPnL := pnl.RealizedProfit.Add(pnl.UnrealizedProfit)
	if totalPnL.GreaterThanOrEqual(decimal.Zero) {
		return decimal.Zero
	}

	capitalPerPair := c.cfg.CapitalUSDT.Div(decimal.NewFromInt(int64(len(c.cfg.Pairs))))
	if capitalPerPair.IsZero() {
		return decimal.Zero
	}

	drawdown := totalPnL.Abs().Div(capitalPerPair).Mul(decimal.NewFromInt(100))
	return drawdown
}
