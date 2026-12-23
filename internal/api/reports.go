package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/justrightnow/mingwenfly-go/internal/reporting"
	"github.com/shopspring/decimal"
)

type ReportRangeFields struct {
	DateFrom string `json:"date_from,omitempty"`
	DateTo   string `json:"date_to,omitempty"`
}

func newReportRangeFields(from, to time.Time, hasFrom, hasTo bool) ReportRangeFields {
	var out ReportRangeFields
	if hasFrom {
		out.DateFrom = from.Format(time.RFC3339)
	}
	if hasTo {
		out.DateTo = to.Format(time.RFC3339)
	}
	return out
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

type summaryReportResponse struct {
	AccountCount     int    `json:"account_count"`
	TransactionCount int    `json:"transaction_count"`
	JournalLines     int    `json:"journal_lines"`
	Income           string `json:"income"`
	Expense          string `json:"expense"`
	Net              string `json:"net"`
	NetWorth         string `json:"net_worth"`
	ReportRangeFields
	DisplayCurrency string `json:"display_currency,omitempty"`
}

type categoryReportResponse struct {
	IncomeByCategory  map[string]string `json:"income_by_category"`
	ExpenseByCategory map[string]string `json:"expense_by_category"`
	ReportRangeFields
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

type accountReportResponse struct {
	Accounts []accountRow `json:"accounts"`
	ReportRangeFields
}

type tagReportResponse struct {
	IncomeByTag  map[string]string `json:"income_by_tag"`
	ExpenseByTag map[string]string `json:"expense_by_tag"`
	TagNames     map[string]string `json:"tag_names"`
	ReportRangeFields
}

type netWorthPoint struct {
	Date     string `json:"date"`
	NetWorth string `json:"net_worth"`
}

type netWorthReportResponse struct {
	CurrentNetWorth string          `json:"current_net_worth"`
	Interval        string          `json:"interval"`
	Points          []netWorthPoint `json:"points"`
	DateFrom        string          `json:"date_from"`
	DateTo          string          `json:"date_to"`
}

type monthlyTotals struct {
	Income  string `json:"income"`
	Expense string `json:"expense"`
	Net     string `json:"net"`
}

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
	stats := reporting.ComputeSummary(accounts, txs)
	result := summaryReportResponse{
		AccountCount:      stats.AccountCount,
		TransactionCount:  stats.TransactionCount,
		JournalLines:      stats.JournalLines,
		Income:            stats.Income.StringFixed(2),
		Expense:           stats.Expense.StringFixed(2),
		Net:               stats.Income.Sub(stats.Expense).StringFixed(2),
		NetWorth:          stats.NetWorth.StringFixed(2),
		ReportRangeFields: newReportRangeFields(from, to, hasFrom, hasTo),
	}
	if target := strings.ToUpper(r.URL.Query().Get("currency")); target != "" {
		converted, err := s.convertTotals(r.Context(), map[string]decimal.Decimal{
			"income": stats.Income, "expense": stats.Expense,
			"net": stats.Income.Sub(stats.Expense), "net_worth": stats.NetWorth,
		}, target)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		result.Income = converted["income"]
		result.Expense = converted["expense"]
		result.Net = converted["net"]
		result.NetWorth = converted["net_worth"]
		result.DisplayCurrency = target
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
	writeJSON(w, 200, categoryReportResponse{
		IncomeByCategory:  decimalMapStrings(reporting.CategoryTotals(txs, domain.TxDeposit)),
		ExpenseByCategory: decimalMapStrings(reporting.CategoryTotals(txs, domain.TxWithdrawal)),
		ReportRangeFields: newReportRangeFields(from, to, hasFrom, hasTo),
	})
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
	flows := reporting.AccountFlows(accounts, txs)
	rows := make([]accountRow, 0, len(flows))
	for _, flow := range flows {
		a := flow.Account
		rows = append(rows, accountRow{
			AccountID: a.ID, Name: a.Name, Type: string(a.Type), Currency: a.Currency, Balance: a.Balance,
			Inflow: flow.Inflow.StringFixed(2), Outflow: flow.Outflow.StringFixed(2),
			NetChange: flow.Inflow.Sub(flow.Outflow).StringFixed(2),
		})
	}
	writeJSON(w, 200, accountReportResponse{
		Accounts:          rows,
		ReportRangeFields: newReportRangeFields(from, to, hasFrom, hasTo),
	})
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
	income, expense := reporting.TagTotals(txs)
	names := make(map[string]string, len(tags))
	for _, t := range tags {
		names[t.ID] = t.Name
	}
	writeJSON(w, 200, tagReportResponse{
		IncomeByTag:       decimalMapStrings(income),
		ExpenseByTag:      decimalMapStrings(expense),
		TagNames:          names,
		ReportRangeFields: newReportRangeFields(from, to, hasFrom, hasTo),
	})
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
	current, series := reporting.NetWorthSeries(accounts, txs, from, to, interval)
	points := make([]netWorthPoint, 0, len(series))
	for _, p := range series {
		points = append(points, netWorthPoint{Date: p.Date, NetWorth: p.NetWorth.StringFixed(2)})
	}
	writeJSON(w, 200, netWorthReportResponse{
		CurrentNetWorth: current.StringFixed(2),
		Interval:        interval,
		Points:          points,
		DateFrom:        from.Format(time.RFC3339),
		DateTo:          to.Format(time.RFC3339),
	})
}

func (s *Server) ledgerRepair(w http.ResponseWriter, r *http.Request) {
	updated, txs, changes, err := s.store.ReconcileBalances(r.Context())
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
	byMonth := reporting.Monthly(txs)
	out := make(map[string]monthlyTotals, len(byMonth))
	for month, t := range byMonth {
		out[month] = monthlyTotals{
			Income:  t.Income.StringFixed(2),
			Expense: t.Expense.StringFixed(2),
			Net:     t.Income.Sub(t.Expense).StringFixed(2),
		}
	}
	writeJSON(w, 200, out)
}
