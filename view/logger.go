package view

import (
	"fmt"
	"log"

	"github.com/shopspring/decimal"

	"flows/config"
	"flows/model"
)

func LogSetup(cfg *config.Config) {
	log.Println("========================================")
	log.Println("  Expert Grid Trading Bot - Gate.io")
	log.Println("========================================")
	log.Printf("Pairs        : %v", cfg.Pairs)
	log.Printf("Upper Price  : %s", cfg.UpperPrice)
	log.Printf("Lower Price  : %s", cfg.LowerPrice)
	log.Printf("Grid Count   : %d", cfg.GridCount)
	log.Printf("Capital USDT : %s", cfg.CapitalUSDT)
	log.Printf("Risk %%       : %s%%", cfg.RiskPercentage)
	log.Printf("Max Drawdown : %s%%", cfg.MaxDrawdownPct)
	log.Printf("State File   : %s", cfg.StateFilePath)
	log.Println("========================================")
}

func LogGridCreated(levels []model.GridLevel) {
	log.Printf("grid dibuat dengan %d level:", len(levels))
	for _, l := range levels {
		log.Printf("  [%d] %s %s @ %s (status: %s)",
			l.Index, l.Side, l.Amount, l.Price, l.Status)
	}
}

func LogOrderPlaced(side, pair string, price, amount decimal.Decimal) {
	log.Printf("ORDER PLACED: %s %s %s @ %s", side, pair, amount, price)
}

func LogOrderFilled(orderID, side string, price, amount, profit decimal.Decimal) {
	log.Printf("ORDER FILLED: %s [%s] %s @ %s | profit: %s", orderID, side, amount, price, profit)
}

func LogRiskEvent(event string, details map[string]interface{}) {
	log.Printf("RISK EVENT: %s", event)
	for k, v := range details {
		log.Printf("  %s: %v", k, v)
	}
}

func LogPnL(report *model.PnLReport) {
	log.Println("--- PnL Report ---")
	log.Printf("  Pair           : %s", report.Pair)
	log.Printf("  Realized       : %s", report.RealizedProfit)
	log.Printf("  Unrealized     : %s", report.UnrealizedProfit)
	log.Printf("  Total Fees     : %s", report.TotalFees)
	log.Printf("  Net Profit     : %s", report.NetProfit)
	log.Printf("  ROI            : %s%%", report.ROI)
	log.Printf("  Win/Loss       : %d/%d", report.WinTrades, report.LossTrades)
	log.Printf("  Max Drawdown   : %s%%", report.MaxDrawdown)
	log.Println("------------------")
}

func LogError(ctx string, err error) {
	log.Printf("ERROR [%s]: %v", ctx, err)
}

func LogStateRecovered(pairCount, orderCount int) {
	log.Printf("STATE RECOVERED: %d pairs, %d active orders", pairCount, orderCount)
}

func LogGateError(label, message string) {
	log.Printf("GATE ERROR: [%s] %s", label, message)
}

func FormatDecimal(d decimal.Decimal) string {
	return fmt.Sprintf("%s", d.StringFixed(8))
}
