// Package reporting contains pure report calculations. HTTP handlers load data,
// call these functions, and format the results for the API contract.
package reporting

import (
	"sort"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/shopspring/decimal"
)

// Summary is the aggregate result for the report summary endpoint.
type Summary struct {
	AccountCount     int
	TransactionCount int
	JournalLines     int
	Income           decimal.Decimal
	Expense          decimal.Decimal
	NetWorth         decimal.Decimal
}

// ComputeSummary aggregates income, expense and net worth. Each movement pair
// is counted once, while splits in the same group remain distinct pairs.
func ComputeSummary(accounts []domain.Account, txs []domain.Transaction) Summary {
	out := Summary{AccountCount: len(accounts), JournalLines: len(txs)}
	for _, a := range accounts {
		if a.IncludeNetWorth {
			balance, _ := decimal.NewFromString(a.Balance)
			out.NetWorth = out.NetWorth.Add(balance)
		}
	}
	seen := make(map[string]bool, len(txs)/2)
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		switch tx.Type {
		case domain.TxDeposit:
			out.Income = out.Income.Add(tx.Amount.Amount)
		case domain.TxWithdrawal:
			out.Expense = out.Expense.Add(tx.Amount.Amount)
		}
	}
	out.TransactionCount = len(seen)
	return out
}

// CategoryTotals sums one transaction type per category, counting each pair once.
func CategoryTotals(txs []domain.Transaction, typ domain.TransactionType) map[string]decimal.Decimal {
	out := make(map[string]decimal.Decimal)
	seen := make(map[string]bool, len(txs)/2)
	for _, tx := range txs {
		if tx.Type != typ || tx.CategoryID == "" || seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		out[tx.CategoryID] = out[tx.CategoryID].Add(tx.Amount.Amount)
	}
	return out
}

// AccountFlow is the inflow/outflow summary for one account.
type AccountFlow struct {
	Account domain.Account
	Inflow  decimal.Decimal
	Outflow decimal.Decimal
}

// AccountFlows computes inflow/outflow per account using ledger.Deltas.
func AccountFlows(accounts []domain.Account, txs []domain.Transaction) []AccountFlow {
	inflow := map[string]decimal.Decimal{}
	outflow := map[string]decimal.Decimal{}
	seen := map[string]bool{}
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		sourceDelta, targetDelta, ok := ledger.Deltas(tx.Type, tx.Amount.Amount)
		if !ok {
			continue
		}
		for id, delta := range map[string]decimal.Decimal{tx.SourceID: sourceDelta, tx.TargetID: targetDelta} {
			if delta.IsPositive() {
				inflow[id] = inflow[id].Add(delta)
			} else if delta.IsNegative() {
				outflow[id] = outflow[id].Add(delta.Neg())
			}
		}
	}
	out := make([]AccountFlow, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, AccountFlow{Account: a, Inflow: inflow[a.ID], Outflow: outflow[a.ID]})
	}
	return out
}

// TagTotals sums income and expense per tag, counting each pair once.
func TagTotals(txs []domain.Transaction) (income, expense map[string]decimal.Decimal) {
	income = map[string]decimal.Decimal{}
	expense = map[string]decimal.Decimal{}
	seen := map[string]bool{}
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		for _, tagID := range tx.TagIDs {
			switch tx.Type {
			case domain.TxDeposit:
				income[tagID] = income[tagID].Add(tx.Amount.Amount)
			case domain.TxWithdrawal:
				expense[tagID] = expense[tagID].Add(tx.Amount.Amount)
			}
		}
	}
	return income, expense
}

// MonthTotals is one row of the monthly report.
type MonthTotals struct {
	Income  decimal.Decimal
	Expense decimal.Decimal
}

// Monthly groups income and expense by UTC month.
func Monthly(txs []domain.Transaction) map[string]MonthTotals {
	out := make(map[string]MonthTotals)
	seen := make(map[string]bool, len(txs)/2)
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		month := tx.Date.UTC().Format("2006-01")
		t := out[month]
		switch tx.Type {
		case domain.TxDeposit:
			t.Income = t.Income.Add(tx.Amount.Amount)
		case domain.TxWithdrawal:
			t.Expense = t.Expense.Add(tx.Amount.Amount)
		}
		out[month] = t
	}
	return out
}

// Point is one net-worth sample.
type Point struct {
	Date     string
	NetWorth decimal.Decimal
}

// NetWorthSeries returns the current net worth and samples between from and to.
// It uses sorted movements and prefix sums so each point is O(log n).
func NetWorthSeries(accounts []domain.Account, txs []domain.Transaction, from, to time.Time, interval string) (decimal.Decimal, []Point) {
	include := map[string]bool{}
	current := decimal.Zero
	for _, a := range accounts {
		if a.IncludeNetWorth {
			include[a.ID] = true
			balance, _ := decimal.NewFromString(a.Balance)
			current = current.Add(balance)
		}
	}
	type movement struct {
		date  time.Time
		delta decimal.Decimal
	}
	movements := make([]movement, 0, len(txs)/2)
	seen := map[string]bool{}
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		sourceDelta, targetDelta, ok := ledger.Deltas(tx.Type, tx.Amount.Amount)
		if !ok {
			continue
		}
		delta := decimal.Zero
		if include[tx.SourceID] {
			delta = delta.Add(sourceDelta)
		}
		if include[tx.TargetID] {
			delta = delta.Add(targetDelta)
		}
		if !delta.IsZero() {
			movements = append(movements, movement{date: tx.Date, delta: delta})
		}
	}
	sort.Slice(movements, func(i, j int) bool { return movements[i].date.Before(movements[j].date) })
	prefix := make([]decimal.Decimal, len(movements)+1)
	for i, m := range movements {
		prefix[i+1] = prefix[i].Add(m.delta)
	}
	totalDelta := prefix[len(movements)]
	netWorthAt := func(at time.Time) decimal.Decimal {
		idx := sort.Search(len(movements), func(i int) bool { return movements[i].date.After(at) })
		after := totalDelta.Sub(prefix[idx])
		return current.Sub(after)
	}
	points := []Point{}
	addPoint := func(at time.Time) {
		points = append(points, Point{Date: at.UTC().Format("2006-01-02"), NetWorth: netWorthAt(at)})
	}
	if interval == "day" {
		cursor := time.Date(from.Year(), from.Month(), from.Day(), 23, 59, 59, 0, time.UTC)
		end := time.Date(to.Year(), to.Month(), to.Day(), 23, 59, 59, 0, time.UTC)
		for i := 0; !cursor.After(end) && i < 366; i++ {
			addPoint(cursor)
			cursor = cursor.AddDate(0, 0, 1)
		}
	} else {
		cursor := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 120; i++ {
			first := time.Date(cursor.Year(), cursor.Month(), 1, 0, 0, 0, 0, time.UTC)
			if first.After(to) {
				break
			}
			pointDate := monthEnd(first)
			if pointDate.After(to) {
				pointDate = to
			}
			if !pointDate.Before(from) {
				addPoint(pointDate)
			}
			cursor = first.AddDate(0, 1, 0)
		}
	}
	return current, points
}

func monthEnd(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month()+1, 0, 23, 59, 59, 0, time.UTC)
}
