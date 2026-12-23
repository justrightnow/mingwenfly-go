package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/service"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

type createTransactionRequest = service.CreateTransactionRequest
type transactionResult = service.TransactionResult
type transactionUpdateRequest = service.TransactionUpdateRequest

func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	var in createTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.svc.Transactions.CreateTransaction(r.Context(), in)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "transaction.created", "transaction_group", result.GroupID, in.Description)
	writeJSON(w, http.StatusCreated, result.Transactions)
}

func (s *Server) getTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.svc.Transactions.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (s *Server) updateTransaction(w http.ResponseWriter, r *http.Request) {
	var in transactionUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.svc.Transactions.UpdateTransaction(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "transaction.updated", "transaction_group", updated.GroupID, updated.Description)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) reconcileTransaction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reconciled *bool `json:"reconciled"`
		Cleared    *bool `json:"cleared"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	updated, err := s.svc.Transactions.ReconcileTransaction(r.Context(), chi.URLParam(r, "id"), in.Reconciled, in.Cleared)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "transaction.reconciled", "transaction_group", updated.GroupID, updated.Description)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteTransaction(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.audit(r, "transaction.deleted", "transaction", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) restoreTransaction(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.RestoreTransaction(r.Context(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "transaction.restored", "transaction", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listDeletedTransactions(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListDeletedTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := parseListOptions(q)
	if !isASCII(opts.search) {
		s.listTransactionsInMemory(w, r, opts)
		return
	}
	dateFrom := q.Get("date_from")
	if len(dateFrom) > 10 {
		dateFrom = dateFrom[:10]
	}
	dateTo := q.Get("date_to")
	if len(dateTo) > 10 {
		dateTo = dateTo[:10]
	}
	page, total, err := s.store.ListTransactionsPage(r.Context(), store.TransactionListOptions{
		AccountID: q.Get("account_id"), Type: q.Get("type"), CategoryID: q.Get("category_id"),
		TagID: q.Get("tag_id"), BudgetID: q.Get("budget_id"), DateFrom: dateFrom, DateTo: dateTo,
		Search: opts.search, Sort: opts.sort, Order: opts.order, Limit: opts.limit, Offset: opts.offset,
	})
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeListJSON(w, page, total)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (s *Server) listTransactionsInMemory(w http.ResponseWriter, r *http.Request, opts listOptions) {
	out, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	q := r.URL.Query()
	out = filterTransactions(out, q)
	less := func(a, b domain.Transaction) bool {
		switch opts.sort {
		case "amount":
			return a.Amount.Amount.LessThan(b.Amount.Amount)
		case "description":
			return strings.ToLower(a.Description) < strings.ToLower(b.Description)
		case "created_at":
			return a.CreatedAt.Before(b.CreatedAt)
		case "type":
			return string(a.Type) < string(b.Type)
		default:
			return a.Date.Before(b.Date)
		}
	}
	match := func(tx domain.Transaction) bool {
		hay := strings.ToLower(tx.Description + " " + tx.Notes + " " + tx.ExternalID + " " + tx.CategoryID + " " + tx.SourceID + " " + tx.TargetID)
		return strings.Contains(hay, opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func filterTransactions(txs []domain.Transaction, q url.Values) []domain.Transaction {
	accountID := q.Get("account_id")
	typ := q.Get("type")
	categoryID := q.Get("category_id")
	tagID := q.Get("tag_id")
	budgetID := q.Get("budget_id")
	dateFrom := q.Get("date_from")
	dateTo := q.Get("date_to")
	out := make([]domain.Transaction, 0, len(txs))
	for _, tx := range txs {
		if accountID != "" && tx.SourceID != accountID && tx.TargetID != accountID {
			continue
		}
		if typ != "" && string(tx.Type) != typ {
			continue
		}
		if categoryID != "" && tx.CategoryID != categoryID {
			continue
		}
		if tagID != "" && !containsString(tx.TagIDs, tagID) {
			continue
		}
		if budgetID != "" && tx.BudgetID != budgetID {
			continue
		}
		date := tx.Date.Format("2006-01-02")
		fromDay := dateFrom
		if len(fromDay) > 10 {
			fromDay = fromDay[:10]
		}
		toDay := dateTo
		if len(toDay) > 10 {
			toDay = toDay[:10]
		}
		if fromDay != "" && date < fromDay {
			continue
		}
		if toDay != "" && date > toDay {
			continue
		}
		out = append(out, tx)
	}
	return out
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func filterTransactionsByRange(txs []domain.Transaction, from, to time.Time, hasFrom, hasTo bool) []domain.Transaction {
	if !hasFrom && !hasTo {
		return txs
	}
	out := make([]domain.Transaction, 0, len(txs))
	for _, tx := range txs {
		if hasFrom && tx.Date.Before(from) {
			continue
		}
		if hasTo && tx.Date.After(to) {
			continue
		}
		out = append(out, tx)
	}
	return out
}

func rangeFields(from, to time.Time, hasFrom, hasTo bool) map[string]any {
	out := map[string]any{}
	if hasFrom {
		out["date_from"] = from.Format(time.RFC3339)
	}
	if hasTo {
		out["date_to"] = to.Format(time.RFC3339)
	}
	return out
}
