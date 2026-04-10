package controller

import (
	"log"
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

func (c *GridBot) InitDailyTracker() {
	c.mu.Lock()
	defer c.mu.Unlock()

	today := time.Now().Format("2006-01-02")

	if c.state.DailyTracker == nil || c.state.DailyTracker.Date != today {
		prevTracker := c.state.DailyTracker
		c.state.DailyTracker = model.NewDailyProfitTracker()

		if prevTracker != nil && prevTracker.NetProfit.LessThan(decimal.Zero) {
			c.state.DailyTracker.ConsecutiveLossDays = prevTracker.ConsecutiveLossDays + 1
		} else {
			c.state.DailyTracker.ConsecutiveLossDays = 0
		}

		log.Printf("daily tracker reset: date=%s, consecutive_loss_days=%d",
			today, c.state.DailyTracker.ConsecutiveLossDays)
	}
}

func (c *GridBot) CheckDailyReset() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state.DailyTracker == nil {
		return true
	}

	today := time.Now().Format("2006-01-02")
	return c.state.DailyTracker.Date != today
}

func (c *GridBot) RecordDailyTrade(trade model.TradeRecord, profitFromTrade decimal.Decimal) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state.DailyTracker == nil {
		c.state.DailyTracker = model.NewDailyProfitTracker()
	}

	dt := c.state.DailyTracker
	dt.TradeCount++
	dt.TotalFees = dt.TotalFees.Add(trade.Fee.Abs())

	if trade.Side == "sell" {
		if profitFromTrade.GreaterThan(decimal.Zero) {
			dt.RealizedProfit = dt.RealizedProfit.Add(profitFromTrade)
			dt.WinCount++
		} else if profitFromTrade.LessThan(decimal.Zero) {
			dt.RealizedLoss = dt.RealizedLoss.Add(profitFromTrade.Abs())
			dt.LossCount++
		}
	}

	dt.NetProfit = dt.RealizedProfit.Sub(dt.RealizedLoss).Sub(dt.TotalFees)
}

func (c *GridBot) CheckDailyTarget() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state.DailyTracker == nil {
		return false
	}

	return c.state.DailyTracker.NetProfit.GreaterThanOrEqual(c.cfg.DailyProfitTarget)
}

func (c *GridBot) OnDailyTargetReached() {
	log.Printf("🎯 DAILY TARGET REACHED: profit=%s",
		c.state.DailyTracker.NetProfit)

	c.mu.Lock()
	c.state.DailyTracker.TargetReached = true
	c.state.DailyTracker.TargetReachedAt = time.Now()
	c.mu.Unlock()

	for pair := range c.grids {
		log.Printf("cancelling all orders for %s (target reached)", pair)
		c.rest.CancelAllOrders(pair)
	}

	if c.csvLogger != nil {
		c.csvLogger.LogDailySummary(c.state.DailyTracker, c.cfg.Pairs[0], c.state.ActiveStrategy)
	}

	c.store.Save(c.state)
	log.Println("bot idle sampai 00:00 WIB reset")
}

func (c *GridBot) IsConsecutiveLossBlocked() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state.DailyTracker == nil {
		return false
	}

	return c.state.DailyTracker.ConsecutiveLossDays >= c.cfg.MaxConsecutiveLossDays
}

func (c *GridBot) GetSmartCooldownDuration() time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state.DailyTracker == nil || c.state.StopLossConfig == nil {
		return 0
	}

	slAmount := c.state.StopLossConfig.DailySLAmount
	if slAmount.IsZero() {
		return 0
	}

	lossRealized := c.state.DailyTracker.RealizedLoss
	severity := lossRealized.Div(slAmount).Mul(decimal.NewFromInt(100))

	severityF, _ := severity.Float64()
	switch {
	case severityF < 30:
		return 0
	case severityF < 60:
		return 15 * time.Minute
	case severityF < 90:
		return 1 * time.Hour
	default:
		return 24 * time.Hour
	}
}

func (c *GridBot) RunDailyResetLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(1 * time.Minute):
			if c.CheckDailyReset() {
				log.Println("🔄 daily reset triggered at 00:00 WIB")
				c.InitDailyTracker()

				if c.IsConsecutiveLossBlocked() {
					log.Printf("⛔ bot paused: %d consecutive loss days (max = %d)",
						c.state.DailyTracker.ConsecutiveLossDays, c.cfg.MaxConsecutiveLossDays)
					continue
				}

				c.state.ActiveStrategy = "smart_entry"

				for _, pair := range c.cfg.Pairs {
					log.Printf("re-evaluating entry for %s after daily reset", pair)
					go c.SmartGridEntry(pair)
				}
			}
		}
	}
}
