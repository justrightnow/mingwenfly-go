package reporting

import (
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func testMovement(group, pair string, typ domain.TransactionType, source, target, amount, date string) []domain.Transaction {
	d, _ := time.Parse("2006-01-02", date)
	line := domain.Transaction{
		ID: pair + "-a", GroupID: group, PairID: pair, Type: typ, SourceID: source, TargetID: target,
		Amount: domain.Money{Amount: decimal.RequireFromString(amount), Currency: "CNY"}, Date: d,
	}
	mirror := line
	mirror.ID = pair + "-b"
	return []domain.Transaction{line, mirror}
}

func TestComputeSummaryAndMonthlyCountPairsOnce(t *testing.T) {
	accounts := []domain.Account{{ID: "a", Currency: "CNY", Balance: "100.00", IncludeNetWorth: true}}
	txs := testMovement("g1", "p1", domain.TxDeposit, "a", "b", "50", "2026-01-02")
	txs = append(txs, testMovement("g2", "p2", domain.TxWithdrawal, "a", "b", "20", "2026-01-03")...)
	summary := ComputeSummary(accounts, txs)
	if summary.TransactionCount != 2 || !summary.Income.Equal(decimal.RequireFromString("50")) ||
		!summary.Expense.Equal(decimal.RequireFromString("20")) || !summary.NetWorth.Equal(decimal.RequireFromString("100")) {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	monthly := Monthly(txs)
	if !monthly["2026-01"].Income.Equal(decimal.RequireFromString("50")) ||
		!monthly["2026-01"].Expense.Equal(decimal.RequireFromString("20")) {
		t.Fatalf("unexpected monthly totals: %+v", monthly)
	}
}

func TestNetWorthSeriesUsesSortedPrefixSums(t *testing.T) {
	accounts := []domain.Account{{ID: "a", Currency: "CNY", Balance: "80.00", IncludeNetWorth: true}}
	txs := testMovement("g1", "p1", domain.TxDeposit, "a", "b", "20", "2026-02-10")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 2, 28, 23, 59, 59, 0, time.UTC)
	current, points := NetWorthSeries(accounts, txs, from, to, "month")
	if !current.Equal(decimal.RequireFromString("80")) {
		t.Fatalf("current = %s", current)
	}
	if len(points) != 2 || !points[0].NetWorth.Equal(decimal.RequireFromString("60")) ||
		!points[1].NetWorth.Equal(decimal.RequireFromString("80")) {
		t.Fatalf("unexpected points: %+v", points)
	}
}
