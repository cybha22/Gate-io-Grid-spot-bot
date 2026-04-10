package controller

import (
	"log"
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
	"flows/strategy"
)

func (c *GridBot) SmartGridEntry(pair string) {
	log.Printf("evaluating smart entry for %s", pair)

	if c.state.DailyTracker != nil && c.state.DailyTracker.IsTradingBlocked() {
		log.Printf("trading blocked for today (target: %v, sl: %v)",
			c.state.DailyTracker.TargetReached, c.state.DailyTracker.SLHit)
		return
	}

	if strategy.IsDeadZone(time.Now()) {
		log.Println("dead zone detected, waiting...")
		return
	}

	candles := c.FetchCandles(pair, "1h", 200)
	if len(candles) < 50 {
		log.Printf("insufficient candle data (%d), need min 50", len(candles))
		return
	}

	regime := strategy.DetectRegime(candles, time.Now())
	log.Printf("regime: trend=%s, volatility=%s (score=%d), session=%s",
		regime.Trend, regime.Volatility, regime.VolScore, regime.Session)

	if regime.Volatility == "extreme" {
		log.Println("extreme volatility detected, staying IDLE")
		return
	}

	signal := strategy.EvaluateEntry(candles, regime)
	log.Printf("signal: type=%s, confidence=%s", signal.Type, signal.Confidence)

	if c.csvLogger != nil {
		c.csvLogger.LogSignal(time.Now(), pair, c.state.ActiveStrategy,
			signal.Type, signal.Confidence, model.CompositeScore{TotalCIS: signal.Confidence},
			signal.Indicators, "evaluate", "smart_entry_evaluation")
	}

	if signal.Type == "strong_buy" || signal.Type == "buy" {
		log.Printf("✅ entry signal confirmed: %s (confidence: %s)", signal.Type, signal.Confidence)
		c.ExecuteSmartGrid(pair, candles, regime, signal)
	} else {
		log.Printf("❌ no entry: signal=%s, will retry in 5 minutes", signal.Type)
		go c.RetryEntryAfterDelay(pair, 5*time.Minute)
	}
}

func (c *GridBot) RetryEntryAfterDelay(pair string, delay time.Duration) {
	select {
	case <-c.ctx.Done():
		return
	case <-time.After(delay):
		c.SmartGridEntry(pair)
	}
}

func (c *GridBot) ExecuteSmartGrid(pair string, candles []model.CandleData, regime model.MarketRegime, signal model.MarketSignal) {
	currentPrice := candles[len(candles)-1].Close
	atrPct := strategy.CalculateATRPercent(candles, 14)

	allocatedCapital := strategy.CalculateCapitalAllocation(regime, c.cfg.CapitalUSDT)
	spacingPct, gridCount := strategy.CalculateDynamicGridParams(regime)

	if gridCount == 0 {
		log.Println("grid count = 0 (extreme conditions), skipping")
		return
	}

	sessionMult := strategy.GetSessionCapitalMultiplier(regime.Session)
	allocatedCapital = allocatedCapital.Mul(decimal.NewFromFloat(sessionMult))

	spacing := currentPrice.Mul(spacingPct)
	halfRange := spacing.Mul(decimal.NewFromInt(int64(gridCount / 2)))
	upperPrice := currentPrice.Add(halfRange)
	lowerPrice := currentPrice.Sub(halfRange)

	log.Printf("smart grid: capital=%s, spacing=%s%%, count=%d, range=[%s, %s]",
		allocatedCapital, spacingPct.Mul(decimal.NewFromInt(100)), gridCount,
		lowerPrice, upperPrice)

	pairInfo, err := c.rest.GetCurrencyPair(pair)
	if err != nil {
		log.Printf("failed to get pair info: %v", err)
		return
	}

	constraint := model.PairConstraint{
		AmountPrecision: pairInfo.AmountPrecision,
		PricePrecision:  pairInfo.Precision,
		MinBaseAmount:   parseDecStr(pairInfo.MinBaseAmount),
		MinQuoteAmount:  parseDecStr(pairInfo.MinQuoteAmount),
		FeeRate:         parseDecStr(pairInfo.Fee),
	}

	calc, err := strategy.CalculateGrid(upperPrice, lowerPrice, gridCount, allocatedCapital, currentPrice, constraint)
	if err != nil {
		log.Printf("grid calculation failed: %v", err)
		return
	}

	c.mu.Lock()
	c.grids[pair] = &model.GridState{
		Pair:         pair,
		Levels:       calc.Levels,
		CurrentPrice: currentPrice,
		IsActive:     true,
		PairInfo:     constraint,
	}
	c.state.Grids[pair] = c.grids[pair]
	c.state.ActiveStrategy = "smart_entry"
	c.mu.Unlock()

	for i := range calc.Levels {
		level := &calc.Levels[i]
		if level.Side == "buy" {
			if err := c.ExecuteBuy(pair, level); err != nil {
				log.Printf("failed to place buy level %d: %v", level.Index, err)
			}
			c.RegisterGridLevelSL(pair, *level)
		} else if level.Side == "sell" {
			if err := c.ExecuteSell(pair, level); err != nil {
				log.Printf("failed to place sell level %d: %v", level.Index, err)
			}
		}

		if c.csvLogger != nil {
			c.csvLogger.LogGridEvent(time.Now(), pair, "initial_place",
				level.Index, level.Side, level.Price, level.Amount,
				level.OrderID, "smart_entry_init", len(calc.Levels), "smart_entry")
		}
	}

	log.Printf("smart grid deployed: %d levels, atr=%s%%", len(calc.Levels), atrPct)
}

func (c *GridBot) FetchCandles(pair, interval string, limit int) []model.CandleData {
	raw, err := c.rest.ListCandlesticks(pair, interval, limit)
	if err != nil {
		log.Printf("failed to fetch candles: %v", err)
		return nil
	}
	return strategy.ParseCandlesticks(raw)
}

func (c *GridBot) RunPeriodicRebalance() {
	ticker := time.NewTicker(4 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if c.state.DailyTracker != nil && c.state.DailyTracker.IsTradingBlocked() {
				continue
			}

			for _, pair := range c.cfg.Pairs {
				log.Printf("rebalance check for %s", pair)

				candles := c.FetchCandles(pair, "1h", 200)
				if len(candles) < 50 {
					continue
				}

				newRegime := strategy.DetectRegime(candles, time.Now())
				if newRegime.Volatility == "extreme" {
					log.Println("extreme volatility, cancelling all grid orders")
					c.rest.CancelAllOrders(pair)
					continue
				}

				log.Printf("rebalance: new regime trend=%s vol=%s, re-deploying grid",
					newRegime.Trend, newRegime.Volatility)

				c.rest.CancelAllOrders(pair)
				signal := strategy.EvaluateEntry(candles, newRegime)

				if signal.Type == "strong_buy" || signal.Type == "buy" || signal.Type == "neutral" {
					c.ExecuteSmartGrid(pair, candles, newRegime, signal)
				} else {
					log.Printf("rebalance: signal is %s, waiting...", signal.Type)
				}

				if c.csvLogger != nil {
					c.csvLogger.LogMarketRegime(time.Now(), pair, "", newRegime.Trend,
						"", newRegime.Volatility, "", newRegime.Session,
						decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero,
						"rebalance_grid", decimal.Zero, decimal.Zero)
				}
			}
		}
	}
}

func parseDecStr(s string) decimal.Decimal {
	d, _ := decimal.NewFromString(s)
	return d
}
