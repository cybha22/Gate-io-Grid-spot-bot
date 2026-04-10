package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

var (
	VIP0MakerFee = decimal.NewFromFloat(0.001)
	VIP0TakerFee = decimal.NewFromFloat(0.001)
)

type Config struct {
	APIKey            string
	APISecret         string
	Pairs             []string
	UpperPrice        decimal.Decimal
	LowerPrice        decimal.Decimal
	AutoGridRange     bool
	GridCount         int
	CapitalUSDT       decimal.Decimal
	AutoCapital       bool
	ReservePercent    decimal.Decimal
	RiskPercentage    decimal.Decimal
	VolatilityFactor  decimal.Decimal
	MaxDrawdownPct    decimal.Decimal
	PollingIntervalMs int
	StateFilePath     string
	MakerFeeRate      decimal.Decimal
	TakerFeeRate      decimal.Decimal
	RoundtripFee      decimal.Decimal

	DailyProfitTarget      decimal.Decimal
	DailyStopLoss          decimal.Decimal
	GridLevelSLPct         decimal.Decimal
	MaxGridSLPerDay        int
	UnrealizedLossWarn     decimal.Decimal
	UnrealizedLossCrit     decimal.Decimal
	UnrealizedLossMax      decimal.Decimal
	FlashCrashPct          decimal.Decimal
	FlashCrashWindowSec    int
	FlashCrashCooldownH    int
	TrailingSLEnabled      bool
	TrailingSLActivation   decimal.Decimal
	TrailingSLDistance     decimal.Decimal
	SellAllOnSL            bool
	MaxConsecutiveLossDays int
	LogDir                 string
}


func LoadFromEnv() (*Config, error) {
	cfg := &Config{}

	cfg.APIKey = os.Getenv("GATE_API_KEY")
	cfg.APISecret = os.Getenv("GATE_API_SECRET")

	if cfg.APIKey == "" || cfg.APISecret == "" {
		return nil, fmt.Errorf("GATE_API_KEY dan GATE_API_SECRET wajib diisi")
	}

	pairsStr := os.Getenv("PAIRS")
	if pairsStr == "" {
		return nil, fmt.Errorf("PAIRS wajib diisi (contoh: BTC_USDT,ETH_USDT)")
	}
	cfg.Pairs = strings.Split(pairsStr, ",")
	for i := range cfg.Pairs {
		cfg.Pairs[i] = strings.TrimSpace(cfg.Pairs[i])
	}

	var err error

	upperStr := os.Getenv("UPPER_PRICE")
	lowerStr := os.Getenv("LOWER_PRICE")

	if upperStr == "" || lowerStr == "" || upperStr == "auto" || lowerStr == "auto" {
		cfg.AutoGridRange = true
	} else {
		cfg.UpperPrice, err = decimal.NewFromString(upperStr)
		if err != nil {
			return nil, fmt.Errorf("UPPER_PRICE format tidak valid: %w", err)
		}
		cfg.LowerPrice, err = decimal.NewFromString(lowerStr)
		if err != nil {
			return nil, fmt.Errorf("LOWER_PRICE format tidak valid: %w", err)
		}
		if cfg.LowerPrice.GreaterThanOrEqual(cfg.UpperPrice) {
			return nil, fmt.Errorf("LOWER_PRICE harus lebih kecil dari UPPER_PRICE")
		}
	}

	cfg.MakerFeeRate = VIP0MakerFee
	cfg.TakerFeeRate = VIP0TakerFee
	cfg.RoundtripFee = cfg.MakerFeeRate.Add(cfg.TakerFeeRate)

	gridCountStr := os.Getenv("GRID_COUNT")
	if gridCountStr == "" {
		return nil, fmt.Errorf("GRID_COUNT wajib diisi")
	}
	cfg.GridCount, err = strconv.Atoi(gridCountStr)
	if err != nil || cfg.GridCount < 2 {
		return nil, fmt.Errorf("GRID_COUNT harus integer >= 2")
	}

	capitalStr := os.Getenv("CAPITAL_USDT")
	if capitalStr == "" || capitalStr == "auto" {
		cfg.AutoCapital = true
	} else {
		cfg.CapitalUSDT, err = decimal.NewFromString(capitalStr)
		if err != nil {
			return nil, fmt.Errorf("CAPITAL_USDT format tidak valid: %w", err)
		}
	}

	cfg.ReservePercent, _ = parseDecimalEnvDefault("RESERVE_PERCENT", "30")

	cfg.RiskPercentage, err = parseDecimalEnvDefault("RISK_PERCENTAGE", "2.0")
	if err != nil {
		return nil, err
	}

	cfg.VolatilityFactor, err = parseDecimalEnvDefault("VOLATILITY_FACTOR", "1.0")
	if err != nil {
		return nil, err
	}

	cfg.MaxDrawdownPct, err = parseDecimalEnvDefault("MAX_DRAWDOWN_PCT", "10.0")
	if err != nil {
		return nil, err
	}

	pollingStr := os.Getenv("POLLING_INTERVAL_MS")
	if pollingStr == "" {
		cfg.PollingIntervalMs = 30000
	} else {
		cfg.PollingIntervalMs, err = strconv.Atoi(pollingStr)
		if err != nil {
			return nil, fmt.Errorf("POLLING_INTERVAL_MS harus integer: %w", err)
		}
	}

	cfg.StateFilePath = os.Getenv("STATE_FILE_PATH")
	if cfg.StateFilePath == "" {
		cfg.StateFilePath = "./grid_state.json"
	}

	cfg.DailyProfitTarget, _ = parseDecimalEnvDefault("DAILY_PROFIT_TARGET", "5.0")
	cfg.DailyStopLoss, _ = parseDecimalEnvDefault("DAILY_STOP_LOSS", "15.0")
	cfg.GridLevelSLPct, _ = parseDecimalEnvDefault("GRID_LEVEL_SL_PCT", "1.5")

	maxGridSLStr := os.Getenv("MAX_GRID_SL_PER_DAY")
	if maxGridSLStr == "" {
		cfg.MaxGridSLPerDay = 3
	} else {
		cfg.MaxGridSLPerDay, _ = strconv.Atoi(maxGridSLStr)
	}

	cfg.UnrealizedLossWarn, _ = parseDecimalEnvDefault("UNREALIZED_LOSS_WARN", "5.0")
	cfg.UnrealizedLossCrit, _ = parseDecimalEnvDefault("UNREALIZED_LOSS_CRIT", "10.0")
	cfg.UnrealizedLossMax, _ = parseDecimalEnvDefault("UNREALIZED_LOSS_MAX", "15.0")
	cfg.FlashCrashPct, _ = parseDecimalEnvDefault("FLASH_CRASH_PCT", "3.0")

	flashWindowStr := os.Getenv("FLASH_CRASH_WINDOW_SEC")
	if flashWindowStr == "" {
		cfg.FlashCrashWindowSec = 300
	} else {
		cfg.FlashCrashWindowSec, _ = strconv.Atoi(flashWindowStr)
	}

	flashCoolStr := os.Getenv("FLASH_CRASH_COOLDOWN_H")
	if flashCoolStr == "" {
		cfg.FlashCrashCooldownH = 2
	} else {
		cfg.FlashCrashCooldownH, _ = strconv.Atoi(flashCoolStr)
	}

	cfg.TrailingSLEnabled = os.Getenv("TRAILING_SL_ENABLED") == "true"
	cfg.TrailingSLActivation, _ = parseDecimalEnvDefault("TRAILING_SL_ACTIVATION", "0.8")
	cfg.TrailingSLDistance, _ = parseDecimalEnvDefault("TRAILING_SL_DISTANCE", "0.3")
	cfg.SellAllOnSL = os.Getenv("SELL_ALL_ON_SL") != "false"

	maxConsLossStr := os.Getenv("MAX_CONSECUTIVE_LOSS_DAYS")
	if maxConsLossStr == "" {
		cfg.MaxConsecutiveLossDays = 3
	} else {
		cfg.MaxConsecutiveLossDays, _ = strconv.Atoi(maxConsLossStr)
	}

	cfg.LogDir = os.Getenv("LOG_DIR")
	if cfg.LogDir == "" {
		cfg.LogDir = "./logs"
	}

	return cfg, nil
}

func parseDecimalEnv(key string) (decimal.Decimal, error) {
	val := os.Getenv(key)
	if val == "" {
		return decimal.Zero, fmt.Errorf("%s wajib diisi", key)
	}
	d, err := decimal.NewFromString(val)
	if err != nil {
		return decimal.Zero, fmt.Errorf("%s format tidak valid: %w", key, err)
	}
	return d, nil
}

func parseDecimalEnvDefault(key, defaultVal string) (decimal.Decimal, error) {
	val := os.Getenv(key)
	if val == "" {
		val = defaultVal
	}
	d, err := decimal.NewFromString(val)
	if err != nil {
		return decimal.Zero, fmt.Errorf("%s format tidak valid: %w", key, err)
	}
	return d, nil
}
