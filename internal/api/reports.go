package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/shopspring/decimal"
)

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactionsByRange(txs, from, to, hasFrom, hasTo)
	income, expense := decimal.Zero, decimal.Zero
	netWorth := decimal.Zero
	for _, a := range accounts {
		if a.IncludeNetWorth {
			balance, _ := decimal.NewFromString(a.Balance)
			netWorth = netWorth.Add(balance)
		}
	}
	// Count each movement pair once; splits within a group are distinct pairs.
	seen := make(map[string]bool, len(txs)/2)
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		switch tx.Type {
		case domain.TxDeposit:
			income = income.Add(tx.Amount.Amount)
		case domain.TxWithdrawal:
			expense = expense.Add(tx.Amount.Amount)
		}
	}
	result := map[string]any{
		"account_count":     len(accounts),
		"transaction_count": len(seen),
		"journal_lines":     len(txs),
		"income":            income.StringFixed(2),
		"expense":           expense.StringFixed(2),
		"net":               income.Sub(expense).StringFixed(2),
		"net_worth":         netWorth.StringFixed(2),
	}
	for k, v := range rangeFields(from, to, hasFrom, hasTo) {
		result[k] = v
	}
	if target := strings.ToUpper(r.URL.Query().Get("currency")); target != "" {
		converted, err := s.convertTotals(r.Context(), map[string]decimal.Decimal{
			"income": income, "expense": expense, "net": income.Sub(expense), "net_worth": netWorth,
		}, target)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		for k, v := range converted {
			result[k] = v
		}
		result["display_currency"] = target
	}
	writeJSON(w, 200, result)
}

func (s *Server) convertTotals(ctx context.Context, values map[string]decimal.Decimal, target string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for name, value := range values {
		source := "CNY"
		if name == "net_worth" {
			accounts, err := s.store.ListAccounts(ctx)
			if err != nil {
				return nil, err
			}
			for _, a := range accounts {
				if a.IncludeNetWorth {
					source = a.Currency
					break
				}
			}
		}
		if source == target {
			out[name] = value.StringFixed(2)
			continue
		}
		rate, err := s.store.GetExchangeRate(ctx, source, target, time.Now().UTC())
		if err != nil {
			return nil, errors.New("exchange rate not found for report currency")
		}
		factor, err := decimal.NewFromString(rate.Rate)
		if err != nil {
			return nil, err
		}
		out[name] = value.Mul(factor).StringFixed(2)
	}
	return out, nil
}

func categoryTotals(txs []domain.Transaction, typ domain.TransactionType) map[string]decimal.Decimal {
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

func (s *Server) categoryReport(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactionsByRange(txs, from, to, hasFrom, hasTo)
	out := map[string]any{
		"income_by_category":  decimalMapStrings(categoryTotals(txs, domain.TxDeposit)),
		"expense_by_category": decimalMapStrings(categoryTotals(txs, domain.TxWithdrawal)),
	}
	for k, v := range rangeFields(from, to, hasFrom, hasTo) {
		out[k] = v
	}
	writeJSON(w, 200, out)
}

func decimalMapStrings(in map[string]decimal.Decimal) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v.StringFixed(2)
	}
	return out
}

func (s *Server) accountReport(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactionsByRange(txs, from, to, hasFrom, hasTo)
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
	type accountRow struct {
		AccountID string `json:"account_id"`
		Name      string `json:"name"`
		Type      string `json:"type"`
		Currency  string `json:"currency"`
		Balance   string `json:"balance"`
		Inflow    string `json:"inflow"`
		Outflow   string `json:"outflow"`
		NetChange string `json:"net_change"`
	}
	rows := make([]accountRow, 0, len(accounts))
	for _, a := range accounts {
		in, out := inflow[a.ID], outflow[a.ID]
		rows = append(rows, accountRow{
			AccountID: a.ID, Name: a.Name, Type: string(a.Type), Currency: a.Currency, Balance: a.Balance,
			Inflow: in.StringFixed(2), Outflow: out.StringFixed(2), NetChange: in.Sub(out).StringFixed(2),
		})
	}
	out := map[string]any{"accounts": rows}
	for k, v := range rangeFields(from, to, hasFrom, hasTo) {
		out[k] = v
	}
	writeJSON(w, 200, out)
}

func (s *Server) tagReport(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	tags, err := s.store.ListTags(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactionsByRange(txs, from, to, hasFrom, hasTo)
	income := map[string]decimal.Decimal{}
	expense := map[string]decimal.Decimal{}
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
	names := make(map[string]string, len(tags))
	for _, t := range tags {
		names[t.ID] = t.Name
	}
	out := map[string]any{
		"income_by_tag":  decimalMapStrings(income),
		"expense_by_tag": decimalMapStrings(expense),
		"tag_names":      names,
	}
	for k, v := range rangeFields(from, to, hasFrom, hasTo) {
		out[k] = v
	}
	writeJSON(w, 200, out)
}

func monthEnd(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month()+1, 0, 23, 59, 59, 0, time.UTC)
}

func (s *Server) netWorthReport(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	if !hasTo {
		to = now
	}
	if !hasFrom {
		from = time.Date(to.Year(), to.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	}
	if to.Before(from) {
		writeErr(w, http.StatusBadRequest, errors.New("date_to must not be before date_from"))
		return
	}
	interval := strings.ToLower(r.URL.Query().Get("interval"))
	if interval == "" {
		interval = "month"
	}
	if interval != "month" && interval != "day" {
		writeErr(w, http.StatusBadRequest, errors.New("interval must be month or day"))
		return
	}
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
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
	netWorthAt := func(at time.Time) decimal.Decimal {
		value := current
		for _, m := range movements {
			if m.date.After(at) {
				value = value.Sub(m.delta)
			}
		}
		return value
	}
	type point struct {
		Date     string `json:"date"`
		NetWorth string `json:"net_worth"`
	}
	points := []point{}
	addPoint := func(at time.Time) {
		points = append(points, point{Date: at.UTC().Format("2006-01-02"), NetWorth: netWorthAt(at).StringFixed(2)})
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
	writeJSON(w, 200, map[string]any{
		"current_net_worth": current.StringFixed(2),
		"interval":          interval,
		"points":            points,
		"date_from":         from.Format(time.RFC3339),
		"date_to":           to.Format(time.RFC3339),
	})
}

func (s *Server) ledgerRepair(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	expected := ledger.RecomputeBalances(accounts, txs)
	type change struct {
		AccountID  string `json:"account_id"`
		Name       string `json:"name"`
		OldBalance string `json:"old_balance"`
		NewBalance string `json:"new_balance"`
	}
	changes := []change{}
	for _, a := range accounts {
		want, ok := expected[a.ID]
		if !ok {
			continue
		}
		current, err := decimal.NewFromString(a.Balance)
		if err != nil || current.Equal(want) {
			continue
		}
		if err := s.store.UpdateBalance(r.Context(), a.ID, want.Sub(current)); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		changes = append(changes, change{
			AccountID: a.ID, Name: a.Name, OldBalance: current.StringFixed(2), NewBalance: want.StringFixed(2),
		})
	}
	updated, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repaired": len(changes),
		"changes":  changes,
		"check":    ledger.Check(updated, txs),
	})
}

func (s *Server) ledgerCheck(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ledger.Check(accounts, txs))
}

func (s *Server) monthlyReport(w http.ResponseWriter, r *http.Request) {
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactionsByRange(txs, from, to, hasFrom, hasTo)
	type totals struct {
		Income  decimal.Decimal
		Expense decimal.Decimal
	}
	byMonth := make(map[string]*totals)
	seen := make(map[string]bool, len(txs)/2)
	for _, tx := range txs {
		if seen[tx.PairKey()] {
			continue
		}
		seen[tx.PairKey()] = true
		month := tx.Date.UTC().Format("2006-01")
		t, ok := byMonth[month]
		if !ok {
			t = &totals{}
			byMonth[month] = t
		}
		switch tx.Type {
		case domain.TxDeposit:
			t.Income = t.Income.Add(tx.Amount.Amount)
		case domain.TxWithdrawal:
			t.Expense = t.Expense.Add(tx.Amount.Amount)
		}
	}
	out := make(map[string]map[string]string, len(byMonth))
	for month, t := range byMonth {
		out[month] = map[string]string{"income": t.Income.StringFixed(2), "expense": t.Expense.StringFixed(2), "net": t.Income.Sub(t.Expense).StringFixed(2)}
	}
	writeJSON(w, 200, out)
}
