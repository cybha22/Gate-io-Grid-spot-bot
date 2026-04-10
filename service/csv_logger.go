package service

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"flows/model"
)

type CSVLogger struct {
	dir     string
	mu      sync.Mutex
	writers map[string]*csv.Writer
	files   map[string]*os.File
}

func NewCSVLogger(dir string) (*CSVLogger, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create log dir: %w", err)
	}

	logger := &CSVLogger{
		dir:     dir,
		writers: make(map[string]*csv.Writer),
		files:   make(map[string]*os.File),
	}

	headers := map[string][]string{
		"trades_log": {
			"timestamp", "trade_id", "pair", "side", "price", "amount",
			"total_usdt", "fee", "fee_currency", "grid_index", "order_type",
			"strategy", "signal_score", "regime_trend", "regime_volatility",
			"session", "rsi", "ema9", "ema21", "atr_pct", "bb_width",
			"daily_profit_so_far", "daily_loss_so_far", "unrealized_pnl",
			"matching_buy_price", "profit_this_trade", "cumulative_profit",
		},
		"signals_log": {
			"timestamp", "pair", "strategy", "signal_type", "confidence",
			"cis_total", "trend_score", "momentum_score", "volatility_score",
			"volume_score", "session_score", "risk_score", "current_price",
			"rsi", "macd_hist", "adx", "atr_pct", "bb_position",
			"ema_alignment", "action_taken", "capital_allocated_pct", "reason",
		},
		"stoploss_events_log": {
			"timestamp", "pair", "sl_layer", "sl_status", "trigger_value",
			"threshold_value", "current_price", "entry_price", "grid_index",
			"daily_loss_total", "unrealized_pnl", "price_drop_pct",
			"price_drop_window", "action_taken", "btc_sold", "usdt_received",
			"loss_realized", "atr_pct", "volatility_score", "strategy",
		},
		"daily_summary_log": {
			"date", "strategy_used", "total_trades", "buy_trades", "sell_trades",
			"win_trades", "loss_trades", "win_rate", "gross_profit", "total_fees",
			"net_profit", "net_loss", "daily_pnl", "roi_pct", "max_drawdown_pct",
			"capital_start", "capital_end", "target_reached", "sl_hit",
			"sl_layer_triggered", "grid_sl_count", "consecutive_loss_days",
		},
		"market_regime_log": {
			"timestamp", "pair", "prev_trend", "new_trend", "prev_volatility",
			"new_volatility", "prev_session", "new_session", "adx", "atr_pct",
			"rsi", "price", "action_taken", "capital_before", "capital_after",
		},
		"grid_events_log": {
			"timestamp", "pair", "event_type", "grid_index", "side", "price",
			"amount", "order_id", "reason", "total_levels", "strategy",
		},
		"errors_log": {
			"timestamp", "error_type", "severity", "source", "message",
			"pair", "action_taken", "retry_count", "resolved",
		},
	}

	for name, header := range headers {
		if err := logger.initFile(name, header); err != nil {
			logger.Close()
			return nil, err
		}
	}

	return logger, nil
}

func (l *CSVLogger) initFile(name string, header []string) error {
	path := filepath.Join(l.dir, name+".csv")

	fileExists := false
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		fileExists = true
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", path, err)
	}

	writer := csv.NewWriter(f)

	if !fileExists {
		if err := writer.Write(header); err != nil {
			f.Close()
			return err
		}
		writer.Flush()
	}

	l.files[name] = f
	l.writers[name] = writer
	return nil
}

func (l *CSVLogger) write(name string, record []string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	w, ok := l.writers[name]
	if !ok {
		return
	}
	w.Write(record)
	w.Flush()
}

func (l *CSVLogger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()

	for name, w := range l.writers {
		w.Flush()
		if f, ok := l.files[name]; ok {
			f.Close()
		}
	}
}

func (l *CSVLogger) LogTrade(
	ts time.Time, tradeID, pair, side string,
	price, amount, totalUSDT, fee decimal.Decimal,
	feeCurrency string, gridIndex int, orderType, strat string,
	signalScore decimal.Decimal, regimeTrend, regimeVol, session string,
	rsi, ema9, ema21, atrPct, bbWidth decimal.Decimal,
	dailyProfit, dailyLoss, unrealizedPnl decimal.Decimal,
	matchBuyPrice, profitTrade, cumProfit decimal.Decimal,
) {
	l.write("trades_log", []string{
		ts.Format(time.RFC3339), tradeID, pair, side,
		price.String(), amount.String(), totalUSDT.String(),
		fee.String(), feeCurrency, fmt.Sprintf("%d", gridIndex),
		orderType, strat, signalScore.String(),
		regimeTrend, regimeVol, session,
		rsi.String(), ema9.String(), ema21.String(),
		atrPct.String(), bbWidth.String(),
		dailyProfit.String(), dailyLoss.String(), unrealizedPnl.String(),
		matchBuyPrice.String(), profitTrade.String(), cumProfit.String(),
	})
}

func (l *CSVLogger) LogSignal(
	ts time.Time, pair, strat, signalType string,
	confidence decimal.Decimal, cis model.CompositeScore,
	indicators map[string]decimal.Decimal,
	actionTaken, reason string,
) {
	getInd := func(key string) string {
		if v, ok := indicators[key]; ok {
			return v.String()
		}
		return "0"
	}

	l.write("signals_log", []string{
		ts.Format(time.RFC3339), pair, strat, signalType,
		confidence.String(), cis.TotalCIS.String(),
		cis.TrendScore.String(), cis.MomentumScore.String(),
		cis.VolatilityScore.String(), cis.VolumeScore.String(),
		cis.SessionScore.String(), cis.RiskScore.String(),
		getInd("price"), getInd("rsi"), getInd("macd_hist"),
		getInd("adx"), getInd("atr_pct"), getInd("bb_position"),
		getInd("ema_alignment"), actionTaken, getInd("capital_pct"), reason,
	})
}

func (l *CSVLogger) LogSLEvent(
	ts time.Time, pair, slLayer, slStatus string,
	triggerValue, thresholdValue, currentPrice, entryPrice decimal.Decimal,
	gridIndex int, dailyLoss, unrealizedPnl, priceDropPct decimal.Decimal,
	priceDropWindow, actionTaken string,
	btcSold, usdtReceived, lossRealized, atrPct decimal.Decimal,
	volScore int, strat string,
) {
	l.write("stoploss_events_log", []string{
		ts.Format(time.RFC3339), pair, slLayer, slStatus,
		triggerValue.String(), thresholdValue.String(),
		currentPrice.String(), entryPrice.String(),
		fmt.Sprintf("%d", gridIndex), dailyLoss.String(),
		unrealizedPnl.String(), priceDropPct.String(),
		priceDropWindow, actionTaken,
		btcSold.String(), usdtReceived.String(),
		lossRealized.String(), atrPct.String(),
		fmt.Sprintf("%d", volScore), strat,
	})
}

func (l *CSVLogger) LogDailySummary(dt *model.DailyProfitTracker, pair, strat string) {
	if dt == nil {
		return
	}

	l.write("daily_summary_log", []string{
		dt.Date, strat,
		fmt.Sprintf("%d", dt.TradeCount),
		"0", "0",
		fmt.Sprintf("%d", dt.WinCount),
		fmt.Sprintf("%d", dt.LossCount),
		dt.WinRate().String(),
		dt.RealizedProfit.String(),
		dt.TotalFees.String(),
		dt.NetProfit.String(),
		dt.RealizedLoss.String(),
		dt.NetProfit.String(),
		"0", "0", "0", "0",
		fmt.Sprintf("%v", dt.TargetReached),
		fmt.Sprintf("%v", dt.SLHit),
		dt.SLLayerTriggered,
		fmt.Sprintf("%d", dt.GridLevelSLCount),
		fmt.Sprintf("%d", dt.ConsecutiveLossDays),
	})
}

func (l *CSVLogger) LogMarketRegime(
	ts time.Time, pair string,
	prevTrend, newTrend, prevVol, newVol, prevSession, newSession string,
	adx, atrPct, rsi, price decimal.Decimal,
	actionTaken string, capitalBefore, capitalAfter decimal.Decimal,
) {
	l.write("market_regime_log", []string{
		ts.Format(time.RFC3339), pair,
		prevTrend, newTrend, prevVol, newVol, prevSession, newSession,
		adx.String(), atrPct.String(), rsi.String(), price.String(),
		actionTaken, capitalBefore.String(), capitalAfter.String(),
	})
}

func (l *CSVLogger) LogGridEvent(
	ts time.Time, pair, eventType string,
	gridIndex int, side string, price, amount decimal.Decimal,
	orderID, reason string, totalLevels int, strat string,
) {
	l.write("grid_events_log", []string{
		ts.Format(time.RFC3339), pair, eventType,
		fmt.Sprintf("%d", gridIndex), side,
		price.String(), amount.String(),
		orderID, reason,
		fmt.Sprintf("%d", totalLevels), strat,
	})
}

func (l *CSVLogger) LogError(
	ts time.Time, errType, severity, source, message, pair, action string,
	retryCount int, resolved bool,
) {
	l.write("errors_log", []string{
		ts.Format(time.RFC3339), errType, severity, source, message,
		pair, action, fmt.Sprintf("%d", retryCount), fmt.Sprintf("%v", resolved),
	})
}
