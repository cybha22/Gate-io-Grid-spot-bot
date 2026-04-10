package controller

import (
	"log"

	"github.com/shopspring/decimal"
)

func (c *GridBot) CheckRisk() string {
	for pair, grid := range c.grids {
		if !grid.IsActive {
			continue
		}

		pnl := c.CalculatePnL()
		if pnl == nil {
			continue
		}

		if pnl.MaxDrawdown.GreaterThan(c.cfg.MaxDrawdownPct) {
			log.Printf("MAX DRAWDOWN terlampaui %s: %.2f%% > %.2f%%",
				pair, pnl.MaxDrawdown.InexactFloat64(), c.cfg.MaxDrawdownPct.InexactFloat64())
			c.HandleMaxDrawdown()
			return "max_drawdown"
		}
	}
	return "ok"
}

func (c *GridBot) HandleMaxDrawdown() error {
	log.Println("menangani max drawdown: membatalkan semua order...")

	for pair := range c.grids {
		_, err := c.rest.CancelAllOrders(pair)
		if err != nil {
			log.Printf("gagal cancel orders %s: %v", pair, err)
		}
	}

	c.PauseTrading()

	if err := c.store.Save(c.state); err != nil {
		log.Printf("gagal simpan state setelah drawdown: %v", err)
	}

	return nil
}

func (c *GridBot) ReduceExposure() error {
	log.Println("mengurangi exposure...")

	for pair, grid := range c.grids {
		grid.Mu.RLock()
		var openCount int
		for _, level := range grid.Levels {
			if level.Status == "open" {
				openCount++
			}
		}
		grid.Mu.RUnlock()

		if openCount > c.cfg.GridCount/2 {
			cancelCount := openCount - c.cfg.GridCount/2
			log.Printf("membatalkan %d order untuk %s", cancelCount, pair)

			grid.Mu.Lock()
			cancelled := 0
			for i := len(grid.Levels) - 1; i >= 0 && cancelled < cancelCount; i-- {
				level := &grid.Levels[i]
				if level.Status == "open" && level.OrderID != "" {
					_, err := c.rest.CancelOrder(level.OrderID, pair)
					if err != nil {
						log.Printf("gagal cancel order %s: %v", level.OrderID, err)
						continue
					}
					level.Status = "cancelled"
					cancelled++
				}
			}
			grid.Mu.Unlock()
		}
	}

	return nil
}

func (c *GridBot) PauseTrading() error {
	log.Println("trading di-pause (IDLE mode)")
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, grid := range c.grids {
		grid.Mu.Lock()
		grid.IsActive = false
		grid.Mu.Unlock()
	}

	return nil
}

func (c *GridBot) ResumeTrading() error {
	log.Println("trading dilanjutkan dari IDLE mode")
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, grid := range c.grids {
		grid.Mu.Lock()
		grid.IsActive = true
		grid.Mu.Unlock()
	}

	return nil
}

func (c *GridBot) SellAllBTC(pair string) error {
	parts := splitPair(pair)
	if len(parts) != 2 {
		return nil
	}

	accounts, err := c.rest.GetBalance(parts[0])
	if err != nil {
		log.Printf("failed to get balance for %s: %v", parts[0], err)
		return err
	}

	for _, acc := range accounts {
		available, _ := decimal.NewFromString(acc.Available)
		if available.GreaterThan(decimal.Zero) {
			log.Printf("selling %s %s at market", available, parts[0])
			_, err := c.rest.CreateMarketOrder(pair, "sell", available)
			if err != nil {
				log.Printf("failed to market sell: %v", err)
				return err
			}
		}
	}
	return nil
}

