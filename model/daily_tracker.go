package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type DailyProfitTracker struct {
	Date                string          `json:"date"`
	RealizedProfit      decimal.Decimal `json:"realized_profit"`
	RealizedLoss        decimal.Decimal `json:"realized_loss"`
	TotalFees           decimal.Decimal `json:"total_fees"`
	NetProfit           decimal.Decimal `json:"net_profit"`
	TradeCount          int             `json:"trade_count"`
	WinCount            int             `json:"win_count"`
	LossCount           int             `json:"loss_count"`
	TargetReached       bool            `json:"target_reached"`
	TargetReachedAt     time.Time       `json:"target_reached_at"`
	SLHit               bool            `json:"sl_hit"`
	SLHitAt             time.Time       `json:"sl_hit_at"`
	SLLayerTriggered    string          `json:"sl_layer_triggered"`
	GridLevelSLCount    int             `json:"grid_level_sl_count"`
	ConsecutiveLossDays int             `json:"consecutive_loss_days"`
}

func NewDailyProfitTracker() *DailyProfitTracker {
	return &DailyProfitTracker{
		Date: time.Now().Format("2006-01-02"),
	}
}

func (d *DailyProfitTracker) IsTradingBlocked() bool {
	return d.TargetReached || d.SLHit
}

func (d *DailyProfitTracker) WinRate() decimal.Decimal {
	if d.TradeCount == 0 {
		return decimal.Zero
	}
	return decimal.NewFromInt(int64(d.WinCount)).Div(decimal.NewFromInt(int64(d.TradeCount))).Mul(decimal.NewFromInt(100))
}
