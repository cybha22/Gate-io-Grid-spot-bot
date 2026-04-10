package model

type BotState struct {
	Version        string                           `json:"version"`
	Grids          map[string]*GridState             `json:"grids"`
	Trades         []TradeRecord                     `json:"trades"`
	PnL            map[string]*PnLReport             `json:"pnl"`
	LastSavedAt    int64                             `json:"last_saved_at"`
	DailyTracker   *DailyProfitTracker               `json:"daily_tracker"`
	StopLossConfig *StopLossConfig                   `json:"stop_loss_config"`
	PriceHistory   map[string]*PriceHistoryRing       `json:"-"`
	GridLevelSLs   map[string][]GridLevelSL           `json:"grid_level_sls"`
	TrailingStops  map[string][]TrailingStopState     `json:"trailing_stops"`
	ActiveStrategy string                            `json:"active_strategy"`
}

func NewBotState() *BotState {
	return &BotState{
		Version:        "2.0.0",
		Grids:          make(map[string]*GridState),
		Trades:         make([]TradeRecord, 0),
		PnL:            make(map[string]*PnLReport),
		PriceHistory:   make(map[string]*PriceHistoryRing),
		GridLevelSLs:   make(map[string][]GridLevelSL),
		TrailingStops:  make(map[string][]TrailingStopState),
		ActiveStrategy: "smart_entry",
	}
}
