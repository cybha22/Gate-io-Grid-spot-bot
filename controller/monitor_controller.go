package controller

import (
	"log"
	"time"

	"github.com/shopspring/decimal"

	gatews "github.com/gateio/gatews/go"

	"flows/model"
	"flows/util"
)

func (c *GridBot) StartMonitoring() error {
	log.Println("memulai monitoring loop...")

	c.ws.SubscribeTicker(c.cfg.Pairs, func(pair string, lastPrice string) {
		price := util.ParseDecimal(lastPrice)
		c.handlePriceUpdate(pair, price)
	})

	c.ws.SubscribeOrderUpdate(c.cfg.Pairs, func(orders []gatews.SpotOrderMsg) {
		c.handleOrderFilled(orders)
	})

	go c.runPeriodicOrderSync()
	go c.runPeriodicStateSave()

	<-c.ctx.Done()
	log.Println("monitoring loop dihentikan")
	return nil
}

func (c *GridBot) handlePriceUpdate(pair string, price decimal.Decimal) {
	c.mu.RLock()
	grid, exists := c.grids[pair]
	c.mu.RUnlock()

	if !exists {
		return
	}

	grid.SetCurrentPrice(price)
	c.RecordPriceHistory(pair, price)

	if c.state.DailyTracker != nil && c.state.DailyTracker.IsTradingBlocked() {
		return
	}

	slStatus := c.CheckAllSLLayers(pair)
	switch slStatus {
	case "emergency":
		c.OnFlashCrash(pair)
		return
	case "sl_hit":
		c.OnDailySLHit()
		return
	case "critical":
		c.ReduceExposure()
	}

	gridSLLevels := c.CheckGridLevelSL(pair)
	for _, idx := range gridSLLevels {
		c.OnGridLevelSL(pair, idx)
	}

	trailingSLLevels := c.CheckTrailingSL(pair)
	for _, idx := range trailingSLLevels {
		c.OnTrailingSLHit(pair, idx)
	}

	c.CheckRisk()
}

func (c *GridBot) handleOrderFilled(orders []gatews.SpotOrderMsg) {
	for _, orderMsg := range orders {
		if orderMsg.Event != "finish" {
			continue
		}

		pair := orderMsg.CurrencyPair
		c.mu.RLock()
		grid, exists := c.grids[pair]
		c.mu.RUnlock()

		if !exists {
			continue
		}

		level := grid.GetLevelByOrderID(orderMsg.Id)
		if level == nil {
			continue
		}

		filledAmount := util.ParseDecimal(orderMsg.Amount)
		left := util.ParseDecimal(orderMsg.Left)

		if !left.IsZero() {
			grid.UpdateLevel(level.Index, func(l *model.GridLevel) {
				l.Filled = l.Filled.Add(filledAmount.Sub(left))
			})
			continue
		}

		grid.UpdateLevel(level.Index, func(l *model.GridLevel) {
			l.Status = "filled"
			l.Filled = filledAmount
		})

		fee := util.ParseDecimal(orderMsg.Fee)
		price := util.ParseDecimal(orderMsg.Price)

		log.Printf("order %s terisi: %s %s @ %s (fee: %s %s)",
			orderMsg.Id, level.Side, filledAmount, price, fee, orderMsg.FeeCurrency)

		trade := c.recordTradeFromWS(orderMsg, level.Index)

		var profitFromTrade decimal.Decimal
		if level.Side == "sell" {
			buyPrice := c.findMatchingBuyPrice(pair, level.Index)
			if !buyPrice.IsZero() {
				profitFromTrade = price.Sub(buyPrice).Mul(filledAmount)
			}
			if err := c.UpdateGridAfterSell(pair, level); err != nil {
				log.Printf("gagal update grid setelah sell: %v", err)
			}
		} else if level.Side == "buy" {
			if err := c.UpdateGridAfterBuy(pair, level); err != nil {
				log.Printf("gagal update grid setelah buy: %v", err)
			}
			c.RegisterGridLevelSL(pair, *level)
		}

		c.RecordDailyTrade(trade, profitFromTrade)

		if c.csvLogger != nil {
			dailyProfit := decimal.Zero
			dailyLoss := decimal.Zero
			if c.state.DailyTracker != nil {
				dailyProfit = c.state.DailyTracker.RealizedProfit
				dailyLoss = c.state.DailyTracker.RealizedLoss
			}
			c.csvLogger.LogTrade(
				trade.Timestamp, trade.OrderID, pair, trade.Side,
				price, filledAmount, price.Mul(filledAmount), fee,
				orderMsg.FeeCurrency, level.Index, "limit",
				c.state.ActiveStrategy, decimal.Zero,
				"", "", "",
				decimal.Zero, decimal.Zero, decimal.Zero,
				decimal.Zero, decimal.Zero,
				dailyProfit, dailyLoss, c.GetUnrealizedPnL(pair),
				c.findMatchingBuyPrice(pair, level.Index),
				profitFromTrade, c.state.DailyTracker.NetProfit,
			)
		}

		if c.CheckDailyTarget() {
			c.OnDailyTargetReached()
			return
		}

		if err := c.store.Save(c.state); err != nil {
			log.Printf("gagal simpan state: %v", err)
		}
	}
}

func (c *GridBot) checkGridBoundary(pair string, currentPrice decimal.Decimal) string {
	if currentPrice.GreaterThan(c.cfg.UpperPrice) {
		return "above_range"
	}
	if currentPrice.LessThan(c.cfg.LowerPrice) {
		return "below_range"
	}
	return "in_range"
}

func (c *GridBot) runPeriodicOrderSync() {
	ticker := time.NewTicker(time.Duration(c.cfg.PollingIntervalMs) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if err := c.periodicOrderSync(); err != nil {
				log.Printf("periodic sync error: %v", err)
			}
		}
	}
}

func (c *GridBot) periodicOrderSync() error {
	for pair, grid := range c.grids {
		grid.Mu.RLock()
		var activeOrders []struct {
			index   int
			orderID string
		}
		for _, level := range grid.Levels {
			if level.Status == "open" && level.OrderID != "" {
				activeOrders = append(activeOrders, struct {
					index   int
					orderID string
				}{level.Index, level.OrderID})
			}
		}
		grid.Mu.RUnlock()

		for _, ao := range activeOrders {
			order, err := c.rest.GetOrder(ao.orderID, pair)
			if err != nil {
				if util.IsOrderNotFound(err) {
					grid.UpdateLevel(ao.index, func(l *model.GridLevel) {
						l.Status = "cancelled"
					})
				}
				continue
			}

			if order.Status == "closed" {
				grid.UpdateLevel(ao.index, func(l *model.GridLevel) {
					l.Status = "filled"
					l.Filled = util.ParseDecimal(order.FilledAmount)
				})

				level := grid.GetLevel(ao.index)
				if level != nil {
					if level.Side == "sell" {
						c.UpdateGridAfterSell(pair, level)
					} else {
						c.UpdateGridAfterBuy(pair, level)
					}
				}

				log.Printf("sync: order %s terisi (terdeteksi via REST)", ao.orderID)
			}
		}
	}

	return nil
}

func (c *GridBot) runPeriodicStateSave() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if err := c.store.Save(c.state); err != nil {
				log.Printf("periodic state save error: %v", err)
			}
		}
	}
}
