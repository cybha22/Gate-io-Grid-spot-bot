package controller

import (
	"fmt"
	"log"

	"github.com/shopspring/decimal"

	gateapi "github.com/gateio/gateapi-go/v6"

	"flows/model"
	"flows/strategy"
	"flows/util"
)

func (c *GridBot) InitializeGrid() error {
	for pair, grid := range c.grids {
		capitalPerPair := c.cfg.CapitalUSDT.Div(decimal.NewFromInt(int64(len(c.cfg.Pairs))))

		calc, err := strategy.CalculateGrid(
			c.cfg.UpperPrice,
			c.cfg.LowerPrice,
			c.cfg.GridCount,
			capitalPerPair,
			grid.CurrentPrice,
			grid.PairInfo,
		)
		if err != nil {
			return fmt.Errorf("gagal kalkulasi grid %s: %w", pair, err)
		}

		grid.Mu.Lock()
		grid.Levels = calc.Levels
		grid.Mu.Unlock()

		log.Printf("grid %s: %d levels, spacing=%s, buy_qty=%s, sell_qty=%s",
			pair, len(calc.Levels), calc.GridSpacing, calc.TotalBuyQty, calc.TotalSellQty)

		if calc.TotalSellQty.GreaterThan(decimal.Zero) {
			parts := splitPair(pair)
			needBuy := true

			if len(parts) >= 2 {
				accounts, err := c.rest.GetBalance(parts[0])
				if err == nil && len(accounts) > 0 {
					existing := util.ParseDecimal(accounts[0].Available)
					if existing.GreaterThanOrEqual(calc.TotalSellQty) {
						log.Printf("saldo %s sudah cukup: %s >= %s, skip initial buy",
							parts[0], existing, calc.TotalSellQty)
						needBuy = false
					} else if existing.GreaterThan(decimal.Zero) {
						deficit := calc.TotalSellQty.Sub(existing)
						log.Printf("saldo %s parsial: %s, masih kurang %s, beli sisa saja",
							parts[0], existing, deficit)
						calc.TotalSellQty = deficit
					}
				}
			}

			if needBuy {
				if err := c.InitialBuy(pair, calc.TotalSellQty); err != nil {
					return fmt.Errorf("initial buy gagal %s: %w", pair, err)
				}
			}

			if err := c.VerifyInitialBuy(pair, calc.TotalSellQty); err != nil {
				log.Printf("warning: verifikasi initial buy %s: %v", pair, err)
			}
		}

		if err := c.PlaceInitialOrders(pair, grid); err != nil {
			return fmt.Errorf("gagal pasang initial orders %s: %w", pair, err)
		}

		if err := c.store.Save(c.state); err != nil {
			log.Printf("gagal simpan state setelah init grid %s: %v", pair, err)
		}
	}

	return nil
}

func (c *GridBot) InitialBuy(pair string, totalSellQty decimal.Decimal) error {
	ticker, err := c.rest.GetTicker(pair)
	if err != nil {
		return fmt.Errorf("gagal fetch harga real-time %s: %w", pair, err)
	}
	currentPrice := util.ParseDecimal(ticker.Last)

	if currentPrice.IsZero() {
		return fmt.Errorf("harga real-time %s = 0, tidak bisa lanjut", pair)
	}

	slippageBuffer := decimal.NewFromFloat(1.02)
	usdtAmount := totalSellQty.Mul(currentPrice).Mul(slippageBuffer)

	grid := c.grids[pair]
	usdtAmount = util.RoundToConstraint(usdtAmount, grid.PairInfo.PricePrecision)

	log.Printf("initial market buy %s: qty=%s BTC, harga=%s, kirim=%s USDT (incl 2%% buffer)",
		pair, totalSellQty, currentPrice, usdtAmount)

	result, err := c.rest.CreateMarketOrder(pair, "buy", usdtAmount)
	if err != nil {
		return fmt.Errorf("market buy gagal: %w", err)
	}

	filledQty := util.ParseDecimal(result.FilledAmount)
	filledTotal := util.ParseDecimal(result.FilledTotal)
	avgPrice := decimal.Zero
	if !filledQty.IsZero() {
		avgPrice = filledTotal.Div(filledQty)
	}

	log.Printf("initial buy %s berhasil: id=%s, filled_qty=%s BTC, filled_total=%s USDT, avg_price=%s, status=%s",
		pair, result.Id, filledQty, filledTotal, avgPrice, result.Status)

	return nil
}

func (c *GridBot) VerifyInitialBuy(pair string, expectedQty decimal.Decimal) error {
	parts := splitPair(pair)
	if len(parts) < 2 {
		return fmt.Errorf("format pair tidak valid: %s", pair)
	}

	baseCurrency := parts[0]
	accounts, err := c.rest.GetBalance(baseCurrency)
	if err != nil {
		return fmt.Errorf("gagal cek saldo %s: %w", baseCurrency, err)
	}

	if len(accounts) == 0 {
		return fmt.Errorf("akun %s tidak ditemukan", baseCurrency)
	}

	available := util.ParseDecimal(accounts[0].Available)

	if available.LessThan(expectedQty) {
		deficit := expectedQty.Sub(available)
		log.Printf("slippage terdeteksi %s: diharapkan=%s, aktual=%s, deficit=%s",
			pair, expectedQty, available, deficit)
	}

	return nil
}

func (c *GridBot) PlaceInitialOrders(pair string, grid *model.GridState) error {
	grid.Mu.RLock()
	levels := make([]gateapi.Order, 0, len(grid.Levels))
	for i, level := range grid.Levels {
		order := gateapi.Order{
			Text:         fmt.Sprintf("t-grid-%d", i),
			CurrencyPair: pair,
			Type:         "limit",
			Account:      "spot",
			Side:         level.Side,
			Amount:       level.Amount.String(),
			Price:        level.Price.String(),
			TimeInForce:  "gtc",
		}
		levels = append(levels, order)
	}
	grid.Mu.RUnlock()

	batchSize := 10
	for i := 0; i < len(levels); i += batchSize {
		end := i + batchSize
		if end > len(levels) {
			end = len(levels)
		}

		batch := levels[i:end]
		results, err := c.rest.CreateBatchOrders(batch)
		if err != nil {
			return fmt.Errorf("batch order gagal (batch %d-%d): %w", i, end-1, err)
		}

		grid.Mu.Lock()
		for j, result := range results {
			levelIdx := i + j
			if levelIdx >= len(grid.Levels) {
				break
			}

			if result.Succeeded {
				grid.Levels[levelIdx].OrderID = result.Id
				grid.Levels[levelIdx].Status = "open"
				log.Printf("order %s terpasang: %s %s @ %s",
					result.Id, grid.Levels[levelIdx].Side, grid.Levels[levelIdx].Amount, grid.Levels[levelIdx].Price)
			} else {
				grid.Levels[levelIdx].Status = "failed"
				log.Printf("order gagal level %d: [%s] %s",
					grid.Levels[levelIdx].Index, result.Label, result.Message)
			}
		}
		grid.Mu.Unlock()
	}

	return nil
}

func splitPair(pair string) []string {
	for i := range pair {
		if pair[i] == '_' {
			return []string{pair[:i], pair[i+1:]}
		}
	}
	return []string{pair}
}

func splitPairBase(pair string) string {
	parts := splitPair(pair)
	return parts[0]
}

