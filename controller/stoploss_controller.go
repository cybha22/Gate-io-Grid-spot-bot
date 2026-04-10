package controller

import (
	"log"
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

func (c *GridBot) InitStopLossSystem() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.state.StopLossConfig = &model.StopLossConfig{
		DailySLAmount:        c.cfg.DailyStopLoss,
		DailySLPercent:       decimal.NewFromFloat(2.0),
		GridLevelSLPct:       c.cfg.GridLevelSLPct,
		MaxGridSLPerDay:      c.cfg.MaxGridSLPerDay,
		UnrealizedLossWarn:   c.cfg.UnrealizedLossWarn,
		UnrealizedLossCrit:   c.cfg.UnrealizedLossCrit,
		UnrealizedLossMax:    c.cfg.UnrealizedLossMax,
		FlashCrashPct:        c.cfg.FlashCrashPct,
		FlashCrashWindowSec:  c.cfg.FlashCrashWindowSec,
		FlashCrashCooldownH:  c.cfg.FlashCrashCooldownH,
		TrailingSLEnabled:    c.cfg.TrailingSLEnabled,
		TrailingSLActivation: c.cfg.TrailingSLActivation,
		TrailingSLDistance:    c.cfg.TrailingSLDistance,
		SellAllOnDailySL:     c.cfg.SellAllOnSL,
	}

	if c.state.PriceHistory == nil {
		c.state.PriceHistory = make(map[string]*model.PriceHistoryRing)
	}
	for _, pair := range c.cfg.Pairs {
		c.state.PriceHistory[pair] = model.NewPriceHistoryRing(600)
	}

	if c.state.GridLevelSLs == nil {
		c.state.GridLevelSLs = make(map[string][]model.GridLevelSL)
	}
	if c.state.TrailingStops == nil {
		c.state.TrailingStops = make(map[string][]model.TrailingStopState)
	}
}

func (c *GridBot) RecordPriceHistory(pair string, price decimal.Decimal) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ring, ok := c.state.PriceHistory[pair]; ok {
		ring.Push(price, time.Now())
	}
}

func (c *GridBot) CheckAllSLLayers(pair string) string {
	if c.CheckFlashCrash(pair) {
		return "emergency"
	}

	if c.CheckDailySL() {
		return "sl_hit"
	}

	unrealizedStatus := c.CheckUnrealizedLoss(pair)
	if unrealizedStatus == "max" {
		return "sl_hit"
	}
	if unrealizedStatus == "critical" {
		return "critical"
	}
	if unrealizedStatus == "warning" {
		return "warning"
	}

	return "ok"
}

func (c *GridBot) CheckDailySL() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.state.DailyTracker == nil {
		return false
	}

	slCfg := c.state.StopLossConfig
	if slCfg == nil {
		return false
	}

	totalLoss := c.GetTotalDailyLoss()
	return totalLoss.GreaterThanOrEqual(slCfg.DailySLAmount)
}

func (c *GridBot) GetTotalDailyLoss() decimal.Decimal {
	if c.state.DailyTracker == nil {
		return decimal.Zero
	}
	return c.state.DailyTracker.RealizedLoss
}

func (c *GridBot) CheckFlashCrash(pair string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	slCfg := c.state.StopLossConfig
	if slCfg == nil {
		return false
	}

	ring, ok := c.state.PriceHistory[pair]
	if !ok || ring.Size < 2 {
		return false
	}

	latest, ok := ring.Latest()
	if !ok {
		return false
	}

	windowAgo := time.Now().Add(-time.Duration(slCfg.FlashCrashWindowSec) * time.Second)
	pastPrice, ok := ring.GetPriceAtTime(windowAgo)
	if !ok || pastPrice.IsZero() {
		return false
	}

	dropPct := pastPrice.Sub(latest.Price).Div(pastPrice).Mul(decimal.NewFromInt(100))
	return dropPct.GreaterThanOrEqual(slCfg.FlashCrashPct)
}

func (c *GridBot) CheckUnrealizedLoss(pair string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	slCfg := c.state.StopLossConfig
	if slCfg == nil {
		return "ok"
	}

	unrealizedLoss := c.GetUnrealizedPnL(pair)
	if unrealizedLoss.GreaterThanOrEqual(decimal.Zero) {
		return "ok"
	}

	absLoss := unrealizedLoss.Abs()

	if absLoss.GreaterThanOrEqual(slCfg.UnrealizedLossMax) {
		return "max"
	}
	if absLoss.GreaterThanOrEqual(slCfg.UnrealizedLossCrit) {
		return "critical"
	}
	if absLoss.GreaterThanOrEqual(slCfg.UnrealizedLossWarn) {
		return "warning"
	}
	return "ok"
}

func (c *GridBot) GetUnrealizedPnL(pair string) decimal.Decimal {
	grid, ok := c.grids[pair]
	if !ok {
		return decimal.Zero
	}

	currentPrice := grid.CurrentPrice
	var unrealized decimal.Decimal

	for _, level := range grid.Levels {
		if level.Side == "buy" && level.Status == "filled" && !level.Filled.IsZero() {
			pnl := currentPrice.Sub(level.Price).Mul(level.Filled)
			unrealized = unrealized.Add(pnl)
		}
	}
	return unrealized
}

func (c *GridBot) GetAvgBuyPrice(pair string) decimal.Decimal {
	today := time.Now().Format("2006-01-02")
	var totalCost, totalAmount decimal.Decimal

	for _, trade := range c.state.Trades {
		if trade.Pair == pair && trade.Side == "buy" && trade.Timestamp.Format("2006-01-02") == today {
			totalCost = totalCost.Add(trade.Price.Mul(trade.Amount))
			totalAmount = totalAmount.Add(trade.Amount)
		}
	}

	if totalAmount.IsZero() {
		return decimal.Zero
	}
	return totalCost.Div(totalAmount)
}

func (c *GridBot) CheckGridLevelSL(pair string) []int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	slCfg := c.state.StopLossConfig
	if slCfg == nil {
		return nil
	}

	grid, ok := c.grids[pair]
	if !ok {
		return nil
	}

	var hitLevels []int
	currentPrice := grid.CurrentPrice

	for _, level := range grid.Levels {
		if level.Side != "buy" || level.Status != "filled" || level.Filled.IsZero() {
			continue
		}

		slPrice := level.Price.Mul(decimal.NewFromInt(1).Sub(slCfg.GridLevelSLPct.Div(decimal.NewFromInt(100))))
		if currentPrice.LessThanOrEqual(slPrice) {
			hitLevels = append(hitLevels, level.Index)
		}
	}

	return hitLevels
}

func (c *GridBot) CheckTrailingSL(pair string) []int {
	c.mu.Lock()
	defer c.mu.Unlock()

	slCfg := c.state.StopLossConfig
	if slCfg == nil || !slCfg.TrailingSLEnabled {
		return nil
	}

	grid, ok := c.grids[pair]
	if !ok {
		return nil
	}

	var hitLevels []int
	currentPrice := grid.CurrentPrice

	trailingStops := c.state.TrailingStops[pair]

	for i := range trailingStops {
		ts := &trailingStops[i]
		if !ts.IsActive {
			continue
		}

		profitPct := currentPrice.Sub(ts.EntryPrice).Div(ts.EntryPrice).Mul(decimal.NewFromInt(100))

		if !ts.Activated && profitPct.GreaterThanOrEqual(slCfg.TrailingSLActivation) {
			ts.Activated = true
			ts.HighestPrice = currentPrice
			ts.TrailingSL = currentPrice.Mul(decimal.NewFromInt(1).Sub(slCfg.TrailingSLDistance.Div(decimal.NewFromInt(100))))
		}

		if ts.Activated {
			if currentPrice.GreaterThan(ts.HighestPrice) {
				ts.HighestPrice = currentPrice
				ts.TrailingSL = currentPrice.Mul(decimal.NewFromInt(1).Sub(slCfg.TrailingSLDistance.Div(decimal.NewFromInt(100))))
			}

			if currentPrice.LessThanOrEqual(ts.TrailingSL) {
				hitLevels = append(hitLevels, ts.LevelIndex)
				ts.IsActive = false
			}
		}
	}

	c.state.TrailingStops[pair] = trailingStops
	return hitLevels
}

func (c *GridBot) OnDailySLHit() {
	log.Println("🛑 DAILY STOP LOSS HIT")

	c.mu.Lock()
	if c.state.DailyTracker != nil {
		c.state.DailyTracker.SLHit = true
		c.state.DailyTracker.SLHitAt = time.Now()
		c.state.DailyTracker.SLLayerTriggered = "daily_sl"
	}
	c.mu.Unlock()

	for pair := range c.grids {
		log.Printf("cancelling all orders for %s", pair)
		c.rest.CancelAllOrders(pair)

		if c.state.StopLossConfig != nil && c.state.StopLossConfig.SellAllOnDailySL {
			c.SellAllBTC(pair)
		}
	}

	if c.csvLogger != nil {
		c.csvLogger.LogSLEvent(time.Now(), "", "daily_sl", "triggered",
			c.GetTotalDailyLoss(), c.state.StopLossConfig.DailySLAmount,
			decimal.Zero, decimal.Zero, 0, c.GetTotalDailyLoss(),
			decimal.Zero, decimal.Zero, "", "sell_all",
			decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero,
			0, "")
	}

	c.store.Save(c.state)
	log.Println("bot akan idle sampai 00:00 WIB reset")
}

func (c *GridBot) OnFlashCrash(pair string) {
	log.Printf("🚨 FLASH CRASH DETECTED on %s", pair)

	c.mu.Lock()
	if c.state.DailyTracker != nil {
		c.state.DailyTracker.SLHit = true
		c.state.DailyTracker.SLHitAt = time.Now()
		c.state.DailyTracker.SLLayerTriggered = "flash_crash"
	}
	c.mu.Unlock()

	c.rest.CancelAllOrders(pair)
	c.SellAllBTC(pair)
	c.store.Save(c.state)
}

func (c *GridBot) OnGridLevelSL(pair string, levelIndex int) {
	log.Printf("grid level %d SL hit on %s", levelIndex, pair)

	grid, ok := c.grids[pair]
	if !ok {
		return
	}

	level := grid.GetLevel(levelIndex)
	if level == nil || level.Filled.IsZero() {
		return
	}

	_, err := c.rest.CreateMarketOrder(pair, "sell", level.Filled)
	if err != nil {
		log.Printf("failed to sell level %d: %v", levelIndex, err)
		return
	}

	grid.UpdateLevel(levelIndex, func(l *model.GridLevel) {
		l.Status = "sl_closed"
	})

	c.mu.Lock()
	if c.state.DailyTracker != nil {
		c.state.DailyTracker.GridLevelSLCount++

		if c.state.DailyTracker.GridLevelSLCount >= c.cfg.MaxGridSLPerDay {
			c.mu.Unlock()
			c.OnDailySLHit()
			return
		}
	}
	c.mu.Unlock()
}

func (c *GridBot) OnTrailingSLHit(pair string, levelIndex int) {
	log.Printf("trailing SL hit level %d on %s (profit locked)", levelIndex, pair)

	grid, ok := c.grids[pair]
	if !ok {
		return
	}

	level := grid.GetLevel(levelIndex)
	if level == nil || level.Filled.IsZero() {
		return
	}

	c.rest.CreateMarketOrder(pair, "sell", level.Filled)

	grid.UpdateLevel(levelIndex, func(l *model.GridLevel) {
		l.Status = "trailing_closed"
	})
}




func (c *GridBot) RegisterGridLevelSL(pair string, level model.GridLevel) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.state.StopLossConfig == nil {
		return
	}

	slPrice := level.Price.Mul(decimal.NewFromInt(1).Sub(c.state.StopLossConfig.GridLevelSLPct.Div(decimal.NewFromInt(100))))

	c.state.GridLevelSLs[pair] = append(c.state.GridLevelSLs[pair], model.GridLevelSL{
		LevelIndex: level.Index,
		EntryPrice: level.Price,
		SLPrice:    slPrice,
		Amount:     level.Amount,
		IsActive:   true,
	})

	if c.state.StopLossConfig.TrailingSLEnabled {
		c.state.TrailingStops[pair] = append(c.state.TrailingStops[pair], model.TrailingStopState{
			LevelIndex:   level.Index,
			EntryPrice:   level.Price,
			HighestPrice: level.Price,
			IsActive:     true,
		})
	}
}
