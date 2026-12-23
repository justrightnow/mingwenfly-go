package service

import (
	"context"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/budgeting"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// BudgetService contains budget rollover and usage orchestration.
type BudgetService struct{ *Service }

// BudgetUsage is a budget plus its computed usage for a period.
type BudgetUsage struct {
	domain.Budget
	Spent            string  `json:"spent"`
	Remaining        string  `json:"remaining"`
	Percent          float64 `json:"percent"`
	TransactionCount int     `json:"transaction_count"`
	OverBudget       bool    `json:"over_budget"`
}

// RolloverBudget advances an expired auto-budget to its current period.
func (s BudgetService) RolloverBudget(ctx context.Context, b domain.Budget) domain.Budget {
	for attempt := 0; attempt < 3; attempt++ {
		if b.AutoBudgetType != "reset" || !b.Active || b.EndDate.IsZero() {
			return b
		}
		now := time.Now().UTC()
		if !b.EndDate.Before(now) {
			return b
		}
		oldEnd := b.EndDate
		next := b
		next.StartDate, next.EndDate = budgeting.AdvancePeriod(b.EndDate, b.AutoBudgetPeriod, now)
		if b.AutoBudgetAmount != "" {
			next.Amount = b.AutoBudgetAmount
		}
		updated, ok, err := s.Store.AdvanceBudgetPeriod(ctx, next, oldEnd)
		if err != nil {
			return b
		}
		if ok {
			return updated
		}
		fresh, err := s.Store.GetBudget(ctx, b.ID)
		if err != nil {
			return b
		}
		b = fresh
	}
	return b
}

// ComputeUsage computes a budget's usage from transactions.
func ComputeBudgetUsage(b domain.Budget, txs []domain.Transaction, from, to time.Time) BudgetUsage {
	usage := budgeting.ComputeUsage(b, txs, from, to)
	return BudgetUsage{
		Budget:           b,
		Spent:            usage.Spent.StringFixed(2),
		Remaining:        usage.Remaining.StringFixed(2),
		Percent:          usage.Percent,
		TransactionCount: usage.TransactionCount,
		OverBudget:       usage.OverBudget,
	}
}
