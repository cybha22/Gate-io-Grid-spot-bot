package controller

import (
	"fmt"
	"log"

	"github.com/shopspring/decimal"

	"flows/config"
	"flows/model"
	"flows/strategy"
	"flows/util"
)

func (c *GridBot) Setup() error {
	if err := c.ValidateConfig(); err != nil {
		return fmt.Errorf("konfigurasi tidak valid: %w", err)
	}

	if c.store.Exists() {
		log.Println("state file ditemukan, memulai recovery...")
		if err := c.RecoverState(); err != nil {
			log.Printf("recovery gagal, memulai setup baru: %v", err)
		} else if c.state.Version != "2.0.0" {
			log.Printf("state version lama (%s), reset ke setup baru (v2.0.0)", c.state.Version)
			c.state = model.NewBotState()

			for pair := range c.grids {
				log.Printf("cancelling old orders for %s", pair)
				c.rest.CancelAllOrders(pair)
			}
			c.grids = make(map[string]*model.GridState)
		} else {
			log.Println("recovery berhasil (v2.0.0)")
			if err := c.SyncWithExchange(); err != nil {
				log.Printf("sync gagal: %v", err)
			}
		}
	}

	for _, pair := range c.cfg.Pairs {
		cp, err := c.rest.GetCurrencyPair(pair)
		if err != nil {
			return fmt.Errorf("gagal ambil info pair %s: %w", pair, err)
		}

		_, err = c.rest.GetFee(pair)
		if err != nil {
			log.Printf("warning: gagal verify fee dari API %s: %v (using VIP0 default)", pair, err)
		}

		constraint := model.PairConstraint{
			AmountPrecision: cp.AmountPrecision,
			PricePrecision:  cp.Precision,
			MinBaseAmount:   util.ParseDecimal(cp.MinBaseAmount),
			MinQuoteAmount:  util.ParseDecimal(cp.MinQuoteAmount),
			FeeRate:         c.cfg.MakerFeeRate,
		}

		makerFee := c.cfg.MakerFeeRate
		takerFee := c.cfg.TakerFeeRate

		ticker, err := c.rest.GetTicker(pair)
		if err != nil {
			return fmt.Errorf("gagal ambil ticker %s: %w", pair, err)
		}
		currentPrice := util.ParseDecimal(ticker.Last)

		if c.cfg.AutoGridRange {
			candles := c.FetchCandles(pair, "1h", 200)
			if len(candles) < 20 {
				return fmt.Errorf("insufficient candle data for auto grid range (%d candles)", len(candles))
			}
			atr := strategy.CalculateATR(candles, 14)
			rangeMult := decimal.NewFromFloat(3.0)
			halfRange := atr.Mul(rangeMult)
			c.cfg.UpperPrice = currentPrice.Add(halfRange)
			c.cfg.LowerPrice = currentPrice.Sub(halfRange)

			c.cfg.UpperPrice = util.RoundToConstraint(c.cfg.UpperPrice, cp.Precision)
			c.cfg.LowerPrice = util.RoundToConstraint(c.cfg.LowerPrice, cp.Precision)

			log.Printf("AUTO GRID RANGE: ATR=%s, upper=%s, lower=%s",
				atr, c.cfg.UpperPrice, c.cfg.LowerPrice)
		}

		gridCount := decimal.NewFromInt(int64(c.cfg.GridCount))
		gridSpacing := c.cfg.UpperPrice.Sub(c.cfg.LowerPrice).Div(gridCount)
		spacingPct := gridSpacing.Div(currentPrice).Mul(decimal.NewFromInt(100))

		roundtripFee := makerFee.Add(takerFee)
		roundtripFeePct := roundtripFee.Mul(decimal.NewFromInt(100))

		if spacingPct.LessThanOrEqual(roundtripFeePct) {
			return fmt.Errorf(
				"MM TIDAK LAYAK %s: grid spacing %.4f%% <= fee roundtrip %.4f%%. "+
					"Profit negatif setiap cycle! Perbesar range atau kurangi grid count",
				pair, spacingPct.InexactFloat64(), roundtripFeePct.InexactFloat64())
		}

		profitPerCyclePct := spacingPct.Sub(roundtripFeePct)

		accounts, err := c.rest.GetBalance("USDT")
		if err != nil {
			return fmt.Errorf("gagal ambil saldo USDT: %w", err)
		}

		if len(accounts) == 0 {
			return fmt.Errorf("akun USDT tidak ditemukan")
		}

		available := util.ParseDecimal(accounts[0].Available)

		if c.cfg.AutoCapital {
			reservePct := c.cfg.ReservePercent.Div(decimal.NewFromInt(100))
			deployPct := decimal.NewFromInt(1).Sub(reservePct)
			c.cfg.CapitalUSDT = available.Mul(deployPct)
			log.Printf("AUTO CAPITAL: saldo=%s USDT, reserve=%s%%, deploy=%s USDT",
				available, c.cfg.ReservePercent, c.cfg.CapitalUSDT.StringFixed(2))
		}

		capitalPerPair := c.cfg.CapitalUSDT.Div(decimal.NewFromInt(int64(len(c.cfg.Pairs))))

		if available.LessThan(capitalPerPair) {
			capitalPerPair = available.Mul(decimal.NewFromFloat(0.70))
			c.cfg.CapitalUSDT = capitalPerPair.Mul(decimal.NewFromInt(int64(len(c.cfg.Pairs))))
			log.Printf("saldo kurang dari config, auto-adjust capital ke %s USDT", c.cfg.CapitalUSDT.StringFixed(2))
		}

		capitalPerGrid := capitalPerPair.Div(gridCount)
		amountPerGrid := capitalPerGrid.Div(currentPrice)
		amountPerGrid = util.RoundToConstraint(amountPerGrid, cp.AmountPrecision)

		profitPerCycleUSDT := capitalPerGrid.Mul(profitPerCyclePct).Div(decimal.NewFromInt(100))
		feePerCycleUSDT := capitalPerGrid.Mul(roundtripFeePct).Div(decimal.NewFromInt(100))

		if amountPerGrid.LessThan(constraint.MinBaseAmount) {
			return fmt.Errorf(
				"MM TIDAK LAYAK %s: amount per grid %s < minimum %s. "+
					"Tambah capital atau kurangi grid count",
				pair, amountPerGrid, constraint.MinBaseAmount)
		}

		quotePerGrid := amountPerGrid.Mul(currentPrice)
		if quotePerGrid.LessThan(constraint.MinQuoteAmount) {
			return fmt.Errorf(
				"MM TIDAK LAYAK %s: quote per grid %s USDT < minimum %s USDT. "+
					"Tambah capital atau kurangi grid count",
				pair, quotePerGrid, constraint.MinQuoteAmount)
		}

		log.Println("========================================")
		log.Printf("  MONEY MANAGEMENT: %s (VIP0)", pair)
		log.Println("========================================")
		log.Printf("  Harga saat ini   : %s USDT", currentPrice)
		log.Printf("  Maker Fee (VIP0) : %s%%", makerFee.Mul(decimal.NewFromInt(100)))
		log.Printf("  Taker Fee (VIP0) : %s%%", takerFee.Mul(decimal.NewFromInt(100)))
		log.Printf("  Fee Roundtrip    : %s%%", roundtripFeePct)
		log.Println("  ───────────────────────────────────")
		if c.cfg.AutoGridRange {
			log.Printf("  Grid Range       : %s - %s USDT (AUTO dari ATR)", c.cfg.LowerPrice, c.cfg.UpperPrice)
		} else {
			log.Printf("  Grid Range       : %s - %s USDT (MANUAL)", c.cfg.LowerPrice, c.cfg.UpperPrice)
		}
		log.Printf("  Grid Count       : %d levels", c.cfg.GridCount)
		log.Printf("  Grid Spacing     : %s USDT (%.4f%%)", gridSpacing, spacingPct.InexactFloat64())
		log.Println("  ───────────────────────────────────")
		log.Printf("  Capital Total    : %s USDT", capitalPerPair)
		log.Printf("  Capital/Grid     : %s USDT", capitalPerGrid)
		log.Printf("  Amount/Grid      : %s %s", amountPerGrid, splitPairBase(pair))
		log.Println("  ───────────────────────────────────")
		log.Printf("  Profit/Cycle     : %s USDT (%.4f%%)", profitPerCycleUSDT.StringFixed(4), profitPerCyclePct.InexactFloat64())
		log.Printf("  Fee/Cycle        : %s USDT (%.4f%%)", feePerCycleUSDT.StringFixed(4), roundtripFeePct.InexactFloat64())
		log.Printf("  Net/Cycle        : %s USDT", profitPerCycleUSDT.Sub(feePerCycleUSDT).StringFixed(4))
		log.Printf("  Breakeven Cycles : 1 (spacing > fee: %.4f%% > %.4f%% ✅)",
			spacingPct.InexactFloat64(), roundtripFeePct.InexactFloat64())
		log.Println("========================================")

		gridState := &model.GridState{
			Pair:         pair,
			CurrentPrice: currentPrice,
			IsActive:     true,
			PairInfo:     constraint,
		}

		c.mu.Lock()
		c.grids[pair] = gridState
		c.state.Grids[pair] = gridState
		c.mu.Unlock()
	}

	return nil
}

func (c *GridBot) RecoverState() error {
	state, err := c.store.Load()
	if err != nil {
		return err
	}

	c.state = state
	for pair, grid := range state.Grids {
		c.grids[pair] = grid
	}

	log.Printf("state recovered: %d pairs, %d trades", len(state.Grids), len(state.Trades))
	return nil
}

func (c *GridBot) SyncWithExchange() error {
	for pair, grid := range c.grids {
		openOrders, err := c.rest.ListOpenOrders(pair)
		if err != nil {
			return fmt.Errorf("gagal ambil open orders %s: %w", pair, err)
		}

		exchangeOrderIDs := make(map[string]bool)
		for _, oo := range openOrders {
			for _, order := range oo.Orders {
				exchangeOrderIDs[order.Id] = true
			}
		}

		grid.Mu.Lock()
		for i := range grid.Levels {
			level := &grid.Levels[i]
			if level.OrderID == "" || level.Status != "open" {
				continue
			}

			if !exchangeOrderIDs[level.OrderID] {
				order, err := c.rest.GetOrder(level.OrderID, pair)
				if err != nil {
					log.Printf("gagal cek order %s: %v", level.OrderID, err)
					continue
				}

				if order.Status == "closed" {
					level.Status = "filled"
					level.Filled = util.ParseDecimal(order.FilledAmount)
					log.Printf("order %s terisi saat offline: filled=%s", level.OrderID, order.FilledAmount)
				} else if order.Status == "cancelled" {
					level.Status = "cancelled"
					log.Printf("order %s dibatalkan saat offline", level.OrderID)
				}
			}
		}
		grid.Mu.Unlock()
	}

	return c.store.Save(c.state)
}

func (c *GridBot) ValidateConfig() error {
	if c.cfg.APIKey == "" || c.cfg.APISecret == "" {
		return fmt.Errorf("API key dan secret wajib diisi")
	}
	if len(c.cfg.Pairs) == 0 {
		return fmt.Errorf("minimal 1 pair harus dikonfigurasi")
	}
	if c.cfg.GridCount < 2 {
		return fmt.Errorf("grid count harus >= 2")
	}
	if !c.cfg.AutoCapital && c.cfg.CapitalUSDT.LessThanOrEqual(decimal.Zero) {
		return fmt.Errorf("capital USDT harus > 0 (atau set CAPITAL_USDT=auto)")
	}
	if !c.cfg.AutoGridRange && c.cfg.LowerPrice.GreaterThanOrEqual(c.cfg.UpperPrice) {
		return fmt.Errorf("lower price harus < upper price (atau set ke 'auto'")
	}
	log.Printf("fee config: maker=%.2f%% taker=%.2f%% roundtrip=%.2f%% (Gate.io VIP0)",
		c.cfg.MakerFeeRate.Mul(decimal.NewFromInt(100)).InexactFloat64(),
		c.cfg.TakerFeeRate.Mul(decimal.NewFromInt(100)).InexactFloat64(),
		c.cfg.RoundtripFee.Mul(decimal.NewFromInt(100)).InexactFloat64())
	return nil
}

var _ = config.VIP0MakerFee
