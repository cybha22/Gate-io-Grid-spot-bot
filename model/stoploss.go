package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type StopLossConfig struct {
	DailySLAmount        decimal.Decimal `json:"daily_sl_amount"`
	DailySLPercent       decimal.Decimal `json:"daily_sl_percent"`
	GridLevelSLPct       decimal.Decimal `json:"grid_level_sl_pct"`
	MaxGridSLPerDay      int             `json:"max_grid_sl_per_day"`
	UnrealizedLossWarn   decimal.Decimal `json:"unrealized_loss_warn"`
	UnrealizedLossCrit   decimal.Decimal `json:"unrealized_loss_crit"`
	UnrealizedLossMax    decimal.Decimal `json:"unrealized_loss_max"`
	FlashCrashPct        decimal.Decimal `json:"flash_crash_pct"`
	FlashCrashWindowSec  int             `json:"flash_crash_window_sec"`
	FlashCrashCooldownH  int             `json:"flash_crash_cooldown_h"`
	TrailingSLEnabled    bool            `json:"trailing_sl_enabled"`
	TrailingSLActivation decimal.Decimal `json:"trailing_sl_activation"`
	TrailingSLDistance   decimal.Decimal `json:"trailing_sl_distance"`
	SellAllOnDailySL     bool            `json:"sell_all_on_daily_sl"`
}

type PriceHistoryEntry struct {
	Price     decimal.Decimal
	Timestamp time.Time
}

type PriceHistoryRing struct {
	Entries  []PriceHistoryEntry
	Capacity int
	Size     int
	Head     int
}

func NewPriceHistoryRing(capacity int) *PriceHistoryRing {
	return &PriceHistoryRing{
		Entries:  make([]PriceHistoryEntry, capacity),
		Capacity: capacity,
	}
}

func (r *PriceHistoryRing) Push(price decimal.Decimal, ts time.Time) {
	r.Entries[r.Head] = PriceHistoryEntry{Price: price, Timestamp: ts}
	r.Head = (r.Head + 1) % r.Capacity
	if r.Size < r.Capacity {
		r.Size++
	}
}

func (r *PriceHistoryRing) GetPriceAtTime(target time.Time) (decimal.Decimal, bool) {
	for i := 0; i < r.Size; i++ {
		idx := (r.Head - 1 - i + r.Capacity) % r.Capacity
		entry := r.Entries[idx]
		if entry.Timestamp.Before(target) || entry.Timestamp.Equal(target) {
			return entry.Price, true
		}
	}
	return decimal.Zero, false
}

func (r *PriceHistoryRing) Latest() (PriceHistoryEntry, bool) {
	if r.Size == 0 {
		return PriceHistoryEntry{}, false
	}
	idx := (r.Head - 1 + r.Capacity) % r.Capacity
	return r.Entries[idx], true
}

type GridLevelSL struct {
	LevelIndex int             `json:"level_index"`
	EntryPrice decimal.Decimal `json:"entry_price"`
	SLPrice    decimal.Decimal `json:"sl_price"`
	Amount     decimal.Decimal `json:"amount"`
	IsActive   bool            `json:"is_active"`
}

type TrailingStopState struct {
	LevelIndex   int             `json:"level_index"`
	EntryPrice   decimal.Decimal `json:"entry_price"`
	HighestPrice decimal.Decimal `json:"highest_price"`
	TrailingSL   decimal.Decimal `json:"trailing_sl"`
	IsActive     bool            `json:"is_active"`
	Activated    bool            `json:"activated"`
}
