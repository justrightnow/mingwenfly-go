package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Server) updateBudget(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	current, err := s.store.GetBudget(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in budgetRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	next := current
	if in.Name != "" {
		next.Name = strings.TrimSpace(in.Name)
	}
	if in.Amount != "" {
		next.Amount = in.Amount
	}
	if in.Currency != "" {
		next.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	}
	if !in.StartDate.IsZero() {
		next.StartDate = in.StartDate
	}
	if !in.EndDate.IsZero() {
		next.EndDate = in.EndDate
	}
	if in.Active != nil {
		next.Active = *in.Active
	}
	if in.Notes != nil {
		next.Notes = *in.Notes
	}
	if err := validateBudget(next.Name, next.Amount, next.Currency, next.StartDate, next.EndDate); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.AutoBudgetType != "" || in.AutoBudgetAmount != "" || in.AutoBudgetPeriod != "" {
		typIn := in.AutoBudgetType
		if typIn == "" {
			typIn = next.AutoBudgetType
		}
		amountIn := in.AutoBudgetAmount
		if amountIn == "" {
			amountIn = next.AutoBudgetAmount
		}
		periodIn := in.AutoBudgetPeriod
		if periodIn == "" {
			periodIn = next.AutoBudgetPeriod
		}
		autoType, autoAmount, autoPeriod, err := normalizeAutoBudget(typIn, amountIn, periodIn, next.Amount)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		next.AutoBudgetType, next.AutoBudgetAmount, next.AutoBudgetPeriod = autoType, autoAmount, autoPeriod
	}
	out, err := s.store.UpdateBudget(r.Context(), next)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r, "budget.updated", "budget", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteBudget(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteBudget(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "budget.deleted", "budget", id, "")
	w.WriteHeader(http.StatusNoContent)
}

type budgetRequest struct {
	Name             string    `json:"name"`
	Amount           string    `json:"amount"`
	Currency         string    `json:"currency"`
	StartDate        time.Time `json:"start_date"`
	EndDate          time.Time `json:"end_date"`
	Active           *bool     `json:"active"`
	Notes            *string   `json:"notes"`
	AutoBudgetType   string    `json:"auto_budget_type"`
	AutoBudgetAmount string    `json:"auto_budget_amount"`
	AutoBudgetPeriod string    `json:"auto_budget_period"`
}

type budgetUsage struct {
	domain.BudgetLimit
	Spent            string  `json:"spent"`
	Remaining        string  `json:"remaining"`
	Percent          float64 `json:"percent"`
	TransactionCount int     `json:"transaction_count"`
	OverBudget       bool    `json:"over_budget"`
}

func monthStart(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

var autoBudgetPeriods = map[string]bool{
	"daily": true, "weekly": true, "monthly": true, "quarterly": true, "yearly": true,
}

func normalizeAutoBudget(typ, amount, period, fallbackAmount string) (string, string, string, error) {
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
	if !autoBudgetPeriods[period] {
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

func nextBudgetPeriod(end time.Time, period string) (time.Time, time.Time) {
	start := end.UTC().Add(time.Second)
	var next time.Time
	switch period {
	case "daily":
		next = start.AddDate(0, 0, 1)
	case "weekly":
		next = start.AddDate(0, 0, 7)
	case "monthly":
		next = start.AddDate(0, 1, 0)
	case "quarterly":
		next = start.AddDate(0, 3, 0)
	default:
		next = start.AddDate(1, 0, 0)
	}
	return start, next.Add(-time.Second)
}

// advanceBudgetPeriod returns the period containing now after advancing an
// expired period end. Daily/weekly steps are computed arithmetically so very
// old budgets cannot exhaust a fixed loop cap; calendar months preserve the
// existing repeated AddDate behavior.
func advanceBudgetPeriod(end time.Time, period string, now time.Time) (time.Time, time.Time) {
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

// rolloverBudget advances an expired auto-budget to its current period and
// resets its amount to the configured auto-budget amount. The database update
// is a compare-and-swap on end_date; if another request changed the budget we
// re-read and retry instead of overwriting its edit.
func (s *Server) rolloverBudget(ctx context.Context, b domain.BudgetLimit) domain.BudgetLimit {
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
		next.StartDate, next.EndDate = advanceBudgetPeriod(b.EndDate, b.AutoBudgetPeriod, now)
		if b.AutoBudgetAmount != "" {
			next.Amount = b.AutoBudgetAmount
		}
		updated, ok, err := s.store.AdvanceBudgetPeriod(ctx, next, oldEnd)
		if err != nil {
			return b
		}
		if ok {
			return updated
		}
		fresh, err := s.store.GetBudget(ctx, b.ID)
		if err != nil {
			return b
		}
		b = fresh
	}
	return b
}

func validateBudget(name, amount, currency string, start, end time.Time) error {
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

func computeBudgetUsage(b domain.BudgetLimit, txs []domain.Transaction, from, to time.Time) budgetUsage {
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
	return budgetUsage{
		BudgetLimit:      b,
		Spent:            spent.StringFixed(2),
		Remaining:        remaining.StringFixed(2),
		Percent:          percent,
		TransactionCount: count,
		OverBudget:       spent.GreaterThan(limit),
	}
}

func (s *Server) createBudget(w http.ResponseWriter, r *http.Request) {
	var in budgetRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	b := domain.BudgetLimit{
		Name: strings.TrimSpace(in.Name), Amount: in.Amount, Currency: strings.ToUpper(strings.TrimSpace(in.Currency)),
		StartDate: in.StartDate, EndDate: in.EndDate, Active: true,
	}
	if in.Active != nil {
		b.Active = *in.Active
	}
	if in.Notes != nil {
		b.Notes = *in.Notes
	}
	if b.StartDate.IsZero() {
		b.StartDate = monthStart(time.Now())
	}
	if b.EndDate.IsZero() {
		b.EndDate = b.StartDate.AddDate(0, 1, 0).Add(-time.Second)
	}
	if err := validateBudget(b.Name, b.Amount, b.Currency, b.StartDate, b.EndDate); err != nil {
		writeErr(w, 400, err)
		return
	}
	autoType, autoAmount, autoPeriod, err := normalizeAutoBudget(in.AutoBudgetType, in.AutoBudgetAmount, in.AutoBudgetPeriod, b.Amount)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	b.AutoBudgetType, b.AutoBudgetAmount, b.AutoBudgetPeriod = autoType, autoAmount, autoPeriod
	out, err := s.store.CreateBudget(r.Context(), b)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.audit(r, "budget.created", "budget", out.ID, out.Name)
	writeJSON(w, 201, out)
}

func (s *Server) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := s.store.ListBudgets(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	for i := range budgets {
		budgets[i] = s.rolloverBudget(r.Context(), budgets[i])
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	out := make([]budgetUsage, 0, len(budgets))
	for _, b := range budgets {
		out = append(out, computeBudgetUsage(b, txs, b.StartDate, b.EndDate))
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b budgetUsage) bool {
		switch opts.sort {
		case "amount":
			da, _ := decimal.NewFromString(a.Amount)
			db, _ := decimal.NewFromString(b.Amount)
			return da.LessThan(db)
		case "percent":
			return a.Percent < b.Percent
		case "start_date":
			return a.StartDate.Before(b.StartDate)
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	match := func(b budgetUsage) bool {
		return strings.Contains(strings.ToLower(b.Name+" "+b.Notes), opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) getBudget(w http.ResponseWriter, r *http.Request) {
	b, err := s.store.GetBudget(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	b = s.rolloverBudget(r.Context(), b)
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, computeBudgetUsage(b, txs, b.StartDate, b.EndDate))
}

func parseDateParam(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.Add(24*time.Hour - time.Second), nil
}

func parseReportRange(q url.Values) (from, to time.Time, hasFrom, hasTo bool, err error) {
	parse := func(raw string, endOfDay bool) (time.Time, error) {
		if raw == "" {
			return time.Time{}, nil
		}
		if t, e := time.Parse(time.RFC3339, raw); e == nil {
			return t, nil
		}
		t, e := time.Parse("2006-01-02", raw)
		if e != nil {
			return time.Time{}, fmt.Errorf("invalid date %q: use YYYY-MM-DD or RFC3339", raw)
		}
		if endOfDay {
			t = t.Add(24*time.Hour - time.Second)
		}
		return t, nil
	}
	if from, err = parse(q.Get("date_from"), false); err != nil {
		return
	}
	if to, err = parse(q.Get("date_to"), true); err != nil {
		return
	}
	hasFrom = !from.IsZero()
	hasTo = !to.IsZero()
	if hasFrom && hasTo && to.Before(from) {
		err = errors.New("date_to must not be before date_from")
	}
	return
}

func (s *Server) budgetReport(w http.ResponseWriter, r *http.Request) {
	budgets, err := s.store.ListBudgets(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	for i := range budgets {
		budgets[i] = s.rolloverBudget(r.Context(), budgets[i])
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	out := make([]budgetUsage, 0, len(budgets))
	for _, b := range budgets {
		start, end := b.StartDate, b.EndDate
		if hasFrom {
			start = from
		}
		if hasTo {
			end = to
		}
		out = append(out, computeBudgetUsage(b, txs, start, end))
	}
	writeJSON(w, 200, map[string]any{
		"budgets":   out,
		"date_from": r.URL.Query().Get("date_from"),
		"date_to":   r.URL.Query().Get("date_to"),
	})
}

func (s *Server) availableBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := s.store.ListBudgets(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for i := range budgets {
		budgets[i] = s.rolloverBudget(r.Context(), budgets[i])
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	from, to, hasFrom, hasTo, err := parseReportRange(r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !hasFrom && !hasTo {
		now := time.Now().UTC()
		from, to = monthStart(now), monthEnd(now)
		hasFrom, hasTo = true, true
	}
	currency := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("currency")))
	if currency == "" {
		for _, b := range budgets {
			if b.Active {
				currency = b.Currency
				break
			}
		}
		if currency == "" {
			currency = "CNY"
		}
	}
	available, spent := decimal.Zero, decimal.Zero
	details := make([]budgetUsage, 0)
	for _, b := range budgets {
		if !b.Active || b.Currency != currency {
			continue
		}
		if hasFrom && b.EndDate.Before(from) {
			continue
		}
		if hasTo && b.StartDate.After(to) {
			continue
		}
		start, end := b.StartDate, b.EndDate
		if hasFrom && from.After(start) {
			start = from
		}
		if hasTo && to.Before(end) {
			end = to
		}
		usage := computeBudgetUsage(b, txs, start, end)
		details = append(details, usage)
		limit, _ := decimal.NewFromString(b.Amount)
		available = available.Add(limit)
		spent = spent.Add(decimal.RequireFromString(usage.Spent))
	}
	remaining := available.Sub(spent)
	percent := 0.0
	if available.IsPositive() {
		f, _ := spent.Div(available).Float64()
		percent = math.Round(f*1000) / 10
	}
	out := map[string]any{
		"currency":     currency,
		"available":    available.StringFixed(2),
		"spent":        spent.StringFixed(2),
		"remaining":    remaining.StringFixed(2),
		"percent":      percent,
		"over_budget":  spent.GreaterThan(available),
		"budget_count": len(details),
		"budgets":      details,
	}
	if hasFrom {
		out["date_from"] = from.Format(time.RFC3339)
	}
	if hasTo {
		out["date_to"] = to.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, out)
}
