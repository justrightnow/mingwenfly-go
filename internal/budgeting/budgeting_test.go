package budgeting

import (
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func TestAdvancePeriodAndComputeUsage(t *testing.T) {
	end := time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC)
	now := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	start, nextEnd := AdvancePeriod(end, "monthly", now)
	if start.Format("2006-01-02") != "2026-03-01" || nextEnd.Format("2006-01-02") != "2026-03-31" {
		t.Fatalf("period = %s .. %s", start, nextEnd)
	}

	budget := domain.BudgetLimit{ID: "b1", Amount: "100.00", Currency: "CNY"}
	tx := domain.Transaction{
		GroupID: "g1", PairID: "p1", Type: domain.TxWithdrawal, BudgetID: "b1",
		Amount: domain.Money{Amount: decimal.RequireFromString("25"), Currency: "CNY"},
		Date:   time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
	}
	mirror := tx
	mirror.ID = "mirror"
	usage := ComputeUsage(budget, []domain.Transaction{tx, mirror}, start, nextEnd)
	if !usage.Spent.Equal(decimal.RequireFromString("25")) || usage.TransactionCount != 1 || usage.OverBudget {
		t.Fatalf("usage = %+v", usage)
	}
}
