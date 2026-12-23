// Package budgeting contains pure budget validation, period and usage logic.
package budgeting

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

var autoPeriods = map[string]bool{
	"daily": true, "weekly": true, "monthly": true, "quarterly": true, "yearly": true,
}

// NormalizeAuto validates and normalizes auto-budget settings.
func NormalizeAuto(typ, amount, period, fallbackAmount string) (string, string, string, error) {
	typ = strings.ToLower(strings.TrimSpace(typ))
	if typ == "" || typ == "none" {
		return "none", "", "", nil
	}
	if typ != "reset" {
		return "", "", "", errors.New("auto_budget_type must be none or reset")
	}
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "monthly"
	}
	if !autoPeriods[period] {
		return "", "", "", errors.New("auto_budget_period must be daily, weekly, monthly, quarterly or yearly")
	}
	amount = strings.TrimSpace(amount)
	if amount == "" {
		amount = fallbackAmount
	}
	d, err := decimal.NewFromString(amount)
	if err != nil || !d.IsPositive() {
		return "", "", "", errors.New("auto_budget_amount must be a positive decimal")
	}
	return "reset", amount, period, nil
}

// AdvancePeriod returns the period containing now after advancing an expired
// period end. Daily/weekly steps are arithmetic so old budgets cannot exhaust a
// fixed loop cap; calendar months preserve repeated AddDate behavior.
func AdvancePeriod(end time.Time, period string, now time.Time) (time.Time, time.Time) {
	start := end.UTC().Add(time.Second)
	periodEnd := func(s time.Time, days, months int) time.Time {
		return s.AddDate(0, months, days).Add(-time.Second)
	}
	switch period {
	case "daily":
		if !start.After(now) {
			steps := int(now.Sub(start).Hours() / 24)
			start = start.AddDate(0, 0, steps)
		}
		return start, periodEnd(start, 1, 0)
	case "weekly":
		if !start.After(now) {
			steps := int(now.Sub(start).Hours() / (24 * 7))
			start = start.AddDate(0, 0, steps*7)
		}
		return start, periodEnd(start, 7, 0)
	}
	months := 12
	switch period {
	case "monthly":
		months = 1
	case "quarterly":
		months = 3
	case "yearly":
		months = 12
	}
	endOfPeriod := periodEnd(start, 0, months)
	for endOfPeriod.Before(now) {
		next := start.AddDate(0, months, 0)
		if !next.After(start) { // defensive guard against malformed periods
			break
		}
		start = next
		endOfPeriod = periodEnd(start, 0, months)
	}
	return start, endOfPeriod
}

// Validate checks the basic budget fields.
func Validate(name, amount, currency string, start, end time.Time) error {
	if strings.TrimSpace(name) == "" || amount == "" || strings.TrimSpace(currency) == "" {
		return errors.New("name, amount and currency are required")
	}
	d, err := decimal.NewFromString(amount)
	if err != nil {
		return fmt.Errorf("invalid amount: %w", err)
	}
	if !d.IsPositive() {
		return errors.New("amount must be positive")
	}
	if end.Before(start) {
		return errors.New("end_date must not be before start_date")
	}
	return nil
}

// Usage is the computed spending summary for one budget.
type Usage struct {
	Spent            decimal.Decimal
	Remaining        decimal.Decimal
	Percent          float64
	TransactionCount int
	OverBudget       bool
}

// ComputeUsage sums matching withdrawal movements in the budget currency and
// date window, counting each pair once.
func ComputeUsage(b domain.BudgetLimit, txs []domain.Transaction, from, to time.Time) Usage {
	spent := decimal.Zero
	count := 0
	seen := make(map[string]bool)
	for _, tx := range txs {
		if tx.Type != domain.TxWithdrawal || tx.BudgetID != b.ID {
			continue
		}
		if tx.Amount.Currency != b.Currency {
			continue
		}
		if tx.Date.Before(from) || tx.Date.After(to) {
			continue
		}
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		spent = spent.Add(tx.Amount.Amount)
		count++
	}
	limit, _ := decimal.NewFromString(b.Amount)
	remaining := limit.Sub(spent)
	percent := 0.0
	if limit.IsPositive() {
		f, _ := spent.Div(limit).Float64()
		percent = math.Round(f*1000) / 10
	}
	return Usage{
		Spent:            spent,
		Remaining:        remaining,
		Percent:          percent,
		TransactionCount: count,
		OverBudget:       spent.GreaterThan(limit),
	}
}
