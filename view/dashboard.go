package view

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"flows/model"
)

func PrintDashboard(state *model.GridState, pnl *model.PnLReport) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════╗")
	fmt.Println("║          GRID BOT DASHBOARD                 ║")
	fmt.Printf("║  Pair: %-20s Active: %-5v   ║\n", state.Pair, state.IsActive)
	fmt.Printf("║  Current Price: %-28s ║\n", state.CurrentPrice)
	fmt.Println("╠══════════════════════════════════════════════╣")

	if pnl != nil {
		fmt.Printf("║  Net Profit : %-20s           ║\n", pnl.NetProfit)
		fmt.Printf("║  ROI        : %-10s%%                    ║\n", pnl.ROI.StringFixed(2))
		fmt.Printf("║  Trades     : %-5d (W:%d L:%d)             ║\n",
			pnl.TotalTrades, pnl.WinTrades, pnl.LossTrades)
		fmt.Printf("║  Drawdown   : %-10s%%                    ║\n", pnl.MaxDrawdown.StringFixed(2))
	}

	fmt.Println("╚══════════════════════════════════════════════╝")
}

func PrintGridTable(levels []model.GridLevel, currentPrice decimal.Decimal) {
	fmt.Println()
	fmt.Println("┌─────┬──────┬────────────────┬────────────────┬──────────┬──────────┐")
	fmt.Println("│  #  │ Side │     Price      │    Amount      │  Status  │  Filled  │")
	fmt.Println("├─────┼──────┼────────────────┼────────────────┼──────────┼──────────┤")

	for _, l := range levels {
		marker := "  "
		if l.Price.Sub(currentPrice).Abs().LessThan(l.Price.Mul(decimal.NewFromFloat(0.001))) {
			marker = "→ "
		}

		status := padRight(l.Status, 8)
		fmt.Printf("│%s%3d │ %-4s │ %14s │ %14s │ %-8s │ %8s │\n",
			marker, l.Index,
			strings.ToUpper(l.Side),
			l.Price.StringFixed(4),
			l.Amount.StringFixed(6),
			status,
			l.Filled.StringFixed(6))
	}

	fmt.Println("└─────┴──────┴────────────────┴────────────────┴──────────┴──────────┘")
}

func PrintTradeHistory(trades []model.TradeRecord) {
	fmt.Println()
	fmt.Println("┌────────────────────┬──────┬──────────────┬──────────────┬──────────────┐")
	fmt.Println("│     Timestamp      │ Side │    Price     │   Amount     │     Fee      │")
	fmt.Println("├────────────────────┼──────┼──────────────┼──────────────┼──────────────┤")

	count := len(trades)
	start := 0
	if count > 20 {
		start = count - 20
	}

	for _, t := range trades[start:] {
		fmt.Printf("│ %18s │ %-4s │ %12s │ %12s │ %12s │\n",
			t.Timestamp.Format("2006-01-02 15:04:05"),
			strings.ToUpper(t.Side),
			t.Price.StringFixed(4),
			t.Amount.StringFixed(6),
			t.Fee.StringFixed(8))
	}

	fmt.Println("└────────────────────┴──────┴──────────────┴──────────────┴──────────────┘")
}

func padRight(s string, length int) string {
	if len(s) >= length {
		return s[:length]
	}
	return s + strings.Repeat(" ", length-len(s))
}
