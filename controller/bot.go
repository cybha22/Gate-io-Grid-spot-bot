package controller

import (
	"context"
	"log"
	"sync"

	"flows/config"
	"flows/model"
	"flows/service"
)

type GridBot struct {
	cfg       *config.Config
	rest      *service.GateREST
	ws        *service.GateWS
	store     *service.StateStore
	state     *model.BotState
	grids     map[string]*model.GridState
	csvLogger *service.CSVLogger
	mu        sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
}

func NewGridBot(cfg *config.Config) (*GridBot, error) {
	rest := service.NewGateREST(cfg.APIKey, cfg.APISecret)

	ws, err := service.NewGateWS(cfg.APIKey, cfg.APISecret)
	if err != nil {
		return nil, err
	}

	store := service.NewStateStore(cfg.StateFilePath)

	csvLogger, err := service.NewCSVLogger(cfg.LogDir)
	if err != nil {
		log.Printf("CSV logger init failed (non-fatal): %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	bot := &GridBot{
		cfg:       cfg,
		rest:      rest,
		ws:        ws,
		store:     store,
		state:     model.NewBotState(),
		grids:     make(map[string]*model.GridState),
		csvLogger: csvLogger,
		ctx:       ctx,
		cancel:    cancel,
	}

	return bot, nil
}

func (c *GridBot) Run() error {
	if err := c.Setup(); err != nil {
		return err
	}

	c.InitStopLossSystem()
	c.InitDailyTracker()

	if c.IsConsecutiveLossBlocked() {
		log.Printf("⛔ bot paused: %d consecutive loss days",
			c.state.DailyTracker.ConsecutiveLossDays)
		go c.RunDailyResetLoop()
		go c.StartMonitoring()
		return nil
	}

	for _, pair := range c.cfg.Pairs {
		go c.SmartGridEntry(pair)
	}

	go c.RunDailyResetLoop()
	go c.RunPeriodicRebalance()

	if err := c.StartMonitoring(); err != nil {
		return err
	}

	return nil
}

func (c *GridBot) Shutdown() error {
	log.Println("memulai graceful shutdown...")
	c.cancel()

	for pair := range c.grids {
		log.Printf("membatalkan semua order untuk %s...", pair)
		_, err := c.rest.CancelAllOrders(pair)
		if err != nil {
			log.Printf("gagal cancel orders %s: %v", pair, err)
		}
	}

	if c.csvLogger != nil && c.state.DailyTracker != nil {
		c.csvLogger.LogDailySummary(c.state.DailyTracker, c.cfg.Pairs[0], c.state.ActiveStrategy)
	}

	if err := c.store.Save(c.state); err != nil {
		log.Printf("gagal simpan state: %v", err)
	} else {
		log.Println("state berhasil disimpan")
	}

	if c.csvLogger != nil {
		c.csvLogger.Close()
	}

	c.ws.Close()
	log.Println("shutdown selesai")
	return nil
}
