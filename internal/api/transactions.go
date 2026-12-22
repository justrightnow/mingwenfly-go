package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

type transactionSplitRequest struct {
	SourceID    string   `json:"source_id"`
	TargetID    string   `json:"target_id"`
	Amount      string   `json:"amount"`
	Currency    string   `json:"currency"`
	Description string   `json:"description"`
	CategoryID  string   `json:"category_id"`
	BudgetID    string   `json:"budget_id"`
	Notes       string   `json:"notes"`
	TagIDs      []string `json:"tag_ids"`
}

type createTransactionRequest struct {
	Type         domain.TransactionType    `json:"type"`
	SourceID     string                    `json:"source_id"`
	TargetID     string                    `json:"target_id"`
	Amount       string                    `json:"amount"`
	Currency     string                    `json:"currency"`
	Description  string                    `json:"description"`
	Date         string                    `json:"date"`
	CategoryID   string                    `json:"category_id"`
	BudgetID     string                    `json:"budget_id"`
	TagIDs       []string                  `json:"tag_ids"`
	ExternalID   string                    `json:"external_id"`
	Notes        string                    `json:"notes"`
	PiggyBankID  string                    `json:"piggy_bank_id"`
	Cleared      bool                      `json:"cleared"`
	Reconciled   bool                      `json:"reconciled"`
	RecurrenceID string                    `json:"recurrence_id"`
	Splits       []transactionSplitRequest `json:"splits"`
}

type transactionResult struct {
	Transactions []domain.Transaction
	GroupID      string
}

type splitSpec struct {
	SourceID    string
	TargetID    string
	Amount      domain.Money
	Description string
	CategoryID  string
	BudgetID    string
	Notes       string
	TagIDs      []string
}

type preparedTransaction struct {
	groupID   string
	lines     []domain.Transaction
	deltas    map[string]decimal.Decimal
	specs     int
	total     decimal.Decimal
	budgetIDs map[string]bool
}

// prepareTransaction validates a request, applies active rules, and builds the
// journal lines and net balance deltas without writing anything. Callers then
// persist the prepared batch atomically (or together with a recurrence update).
func (s *Server) prepareTransaction(ctx context.Context, in createTransactionRequest) (preparedTransaction, int, error) {
	if !in.Type.Valid() {
		return preparedTransaction{}, http.StatusBadRequest, errors.New("invalid transaction type")
	}
	date := time.Now().UTC()
	var err error
	if in.Date != "" {
		date, err = time.Parse(time.RFC3339, in.Date)
		if err != nil {
			return preparedTransaction{}, http.StatusBadRequest, fmt.Errorf("invalid date: %w", err)
		}
	}
	if len(in.Splits) == 1 {
		return preparedTransaction{}, http.StatusBadRequest, errors.New("splits must contain at least 2 entries")
	}
	specs := make([]splitSpec, 0, max(1, len(in.Splits)))
	if len(in.Splits) >= 2 {
		for i, sp := range in.Splits {
			sourceID := strings.TrimSpace(sp.SourceID)
			if sourceID == "" {
				sourceID = in.SourceID
			}
			targetID := strings.TrimSpace(sp.TargetID)
			if targetID == "" {
				targetID = in.TargetID
			}
			amount := strings.TrimSpace(sp.Amount)
			if amount == "" {
				return preparedTransaction{}, http.StatusBadRequest, fmt.Errorf("split %d: amount is required", i+1)
			}
			currency := sp.Currency
			if currency == "" {
				currency = in.Currency
			}
			money, err := domain.NewMoney(amount, currency)
			if err != nil {
				return preparedTransaction{}, http.StatusBadRequest, fmt.Errorf("split %d: %w", i+1, err)
			}
			description := sp.Description
			if description == "" {
				description = in.Description
			}
			categoryID := sp.CategoryID
			if categoryID == "" {
				categoryID = in.CategoryID
			}
			budgetID := sp.BudgetID
			if budgetID == "" {
				budgetID = in.BudgetID
			}
			notes := sp.Notes
			if notes == "" {
				notes = in.Notes
			}
			tagIDs := sp.TagIDs
			if tagIDs == nil {
				tagIDs = in.TagIDs
			}
			specs = append(specs, splitSpec{
				SourceID: sourceID, TargetID: targetID, Amount: money,
				Description: description, CategoryID: categoryID, BudgetID: budgetID,
				Notes: notes, TagIDs: tagIDs,
			})
		}
	} else {
		money, err := domain.NewMoney(in.Amount, in.Currency)
		if err != nil {
			return preparedTransaction{}, http.StatusBadRequest, err
		}
		specs = append(specs, splitSpec{
			SourceID: in.SourceID, TargetID: in.TargetID, Amount: money,
			Description: in.Description, CategoryID: in.CategoryID, BudgetID: in.BudgetID,
			Notes: in.Notes, TagIDs: in.TagIDs,
		})
	}

	groupID := uuid.NewString()
	now := time.Now().UTC()
	ruleList, _ := s.activeRules(ctx)
	lines := make([]domain.Transaction, 0, len(specs)*2)
	deltas := make(map[string]decimal.Decimal, len(specs)*2)
	budgetIDs := make(map[string]bool)
	total := decimal.Zero
	for i, sp := range specs {
		src, err := s.store.GetAccount(ctx, sp.SourceID)
		if err != nil {
			return preparedTransaction{}, http.StatusBadRequest, errors.New("source account not found")
		}
		target, err := s.store.GetAccount(ctx, sp.TargetID)
		if err != nil {
			return preparedTransaction{}, http.StatusBadRequest, errors.New("target account not found")
		}
		if err := ledger.ValidateMovement(in.Type, src, target, sp.Amount.Amount, sp.Amount.Currency); err != nil {
			if len(specs) > 1 {
				return preparedTransaction{}, http.StatusBadRequest, fmt.Errorf("split %d: %w", i+1, err)
			}
			return preparedTransaction{}, http.StatusBadRequest, err
		}
		pairID := uuid.NewString()
		left := domain.Transaction{
			ID: uuid.NewString(), GroupID: groupID, PairID: pairID, Type: in.Type, SourceID: sp.SourceID, TargetID: sp.TargetID,
			Amount: sp.Amount, Description: sp.Description, Date: date, CategoryID: sp.CategoryID,
			BudgetID: sp.BudgetID, TagIDs: sp.TagIDs, ExternalID: in.ExternalID, Notes: sp.Notes,
			PiggyBankID: in.PiggyBankID, Cleared: in.Cleared, Reconciled: in.Reconciled, RecurrenceID: in.RecurrenceID, CreatedAt: now,
		}
		left = rules.Apply(left, ruleList)
		right := left
		right.ID = uuid.NewString()
		right.TagIDs = append([]string(nil), left.TagIDs...)
		lines = append(lines, left, right)

		var sourceDelta, targetDelta decimal.Decimal
		switch in.Type {
		case domain.TxWithdrawal, domain.TxTransfer, domain.TxReconciliation:
			sourceDelta = sp.Amount.Amount.Neg()
			targetDelta = sp.Amount.Amount
		case domain.TxDeposit, domain.TxOpening:
			sourceDelta = sp.Amount.Amount
			targetDelta = sp.Amount.Amount.Neg()
		}
		deltas[sp.SourceID] = deltas[sp.SourceID].Add(sourceDelta)
		deltas[sp.TargetID] = deltas[sp.TargetID].Add(targetDelta)
		total = total.Add(sp.Amount.Amount)
		if left.Type == domain.TxWithdrawal && left.BudgetID != "" {
			budgetIDs[left.BudgetID] = true
		}
	}
	return preparedTransaction{groupID: groupID, lines: lines, deltas: deltas, specs: len(specs), total: total, budgetIDs: budgetIDs}, http.StatusCreated, nil
}

// emitTransactionCreated performs post-commit side effects shared by direct
// transactions and recurrence execution.
func (s *Server) emitTransactionCreated(ctx context.Context, prep preparedTransaction) {
	first := prep.lines[0]
	eventAmount := first.Amount.String()
	if prep.specs > 1 {
		eventAmount = prep.total.StringFixed(2)
	}
	s.dispatchEvent(ctx, "transaction.created", map[string]any{
		"group_id":    prep.groupID,
		"type":        string(first.Type),
		"source_id":   first.SourceID,
		"target_id":   first.TargetID,
		"amount":      eventAmount,
		"currency":    first.Amount.Currency,
		"description": first.Description,
		"date":        first.Date.Format(time.RFC3339),
		"category_id": first.CategoryID,
		"budget_id":   first.BudgetID,
		"splits":      prep.specs,
	})
	if len(prep.budgetIDs) == 0 {
		return
	}
	if txs, err := s.store.ListTransactions(ctx); err == nil {
		for budgetID := range prep.budgetIDs {
			budget, err := s.store.GetBudget(ctx, budgetID)
			if err != nil {
				continue
			}
			budget = s.rolloverBudget(ctx, budget)
			usage := computeBudgetUsage(budget, txs, budget.StartDate, budget.EndDate)
			if !usage.OverBudget {
				continue
			}
			message := fmt.Sprintf("Budget %q spent %s of %s (%.1f%%)", budget.Name, usage.Spent, budget.Amount, usage.Percent)
			s.createNotification(ctx, "Budget exceeded: "+budget.Name, message, "warning")
			s.dispatchEvent(ctx, "budget.over_budget", map[string]any{
				"budget_id": budget.ID, "name": budget.Name, "amount": budget.Amount,
				"spent": usage.Spent, "remaining": usage.Remaining, "percent": usage.Percent,
			})
		}
	}
}

// createTransactionInternal is shared by the API, CSV import, and recurrences
// so every path applies the same validation, rules, and balance updates.
// Requests with splits create one balanced journal pair per split inside a
// single transaction group.
func (s *Server) createTransactionInternal(ctx context.Context, in createTransactionRequest) (transactionResult, int, error) {
	prep, status, err := s.prepareTransaction(ctx, in)
	if err != nil {
		return transactionResult{}, status, err
	}
	if err := s.store.CreateTransactionsWithBalances(ctx, prep.lines, prep.deltas); err != nil {
		return transactionResult{}, http.StatusInternalServerError, err
	}
	s.emitTransactionCreated(ctx, prep)
	return transactionResult{Transactions: prep.lines, GroupID: prep.groupID}, http.StatusCreated, nil
}

func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	var in createTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	result, status, err := s.createTransactionInternal(r.Context(), in)
	if err != nil {
		writeErr(w, status, err)
		return
	}
	s.audit(r, "transaction.created", "transaction_group", result.GroupID, in.Description)
	writeJSON(w, status, result.Transactions)
}

func (s *Server) getTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.store.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil || tx.Deleted {
		writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
		return
	}
	if links, err := s.store.ListTransactionLinks(r.Context(), tx.ID, ""); err == nil {
		tx.Links = links
	}
	writeJSON(w, http.StatusOK, tx)
}

type transactionUpdateRequest struct {
	Description *string   `json:"description"`
	CategoryID  *string   `json:"category_id"`
	BudgetID    *string   `json:"budget_id"`
	Notes       *string   `json:"notes"`
	Cleared     *bool     `json:"cleared"`
	Reconciled  *bool     `json:"reconciled"`
	TagIDs      *[]string `json:"tag_ids"`
}

func (s *Server) updateTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.store.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil || tx.Deleted {
		writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
		return
	}
	oldPairKey := tx.PairKey()
	var in transactionUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.Description != nil {
		tx.Description = *in.Description
	}
	if in.CategoryID != nil {
		tx.CategoryID = *in.CategoryID
	}
	if in.BudgetID != nil {
		tx.BudgetID = *in.BudgetID
	}
	if in.Notes != nil {
		tx.Notes = *in.Notes
	}
	if in.Cleared != nil {
		tx.Cleared = *in.Cleared
	}
	if in.Reconciled != nil {
		tx.Reconciled = *in.Reconciled
		if tx.Reconciled && in.Cleared == nil {
			tx.Cleared = true
		}
	}
	if in.TagIDs != nil {
		tx.TagIDs = *in.TagIDs
	}
	// Update the selected movement pair (both mirrored lines) atomically.
	// Other splits in the same group keep their own metadata.
	count, err := s.store.UpdateTransactionPair(r.Context(), tx.GroupID, oldPairKey, tx, in.TagIDs != nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if count == 0 {
		writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
		return
	}
	updated, err := s.store.GetTransaction(r.Context(), tx.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if links, err := s.store.ListTransactionLinks(r.Context(), updated.ID, ""); err == nil {
		updated.Links = links
	}
	s.audit(r, "transaction.updated", "transaction_group", updated.GroupID, updated.Description)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) reconcileTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.store.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil || tx.Deleted {
		writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
		return
	}
	var in struct {
		Reconciled *bool `json:"reconciled"`
		Cleared    *bool `json:"cleared"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	reconciled := true
	if in.Reconciled != nil {
		reconciled = *in.Reconciled
	}
	cleared := reconciled
	if in.Cleared != nil {
		cleared = *in.Cleared
	}
	if err := s.store.SetTransactionReconciled(r.Context(), tx.ID, reconciled, cleared); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated, err := s.store.GetTransaction(r.Context(), tx.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if links, err := s.store.ListTransactionLinks(r.Context(), updated.ID, ""); err == nil {
		updated.Links = links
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
	// SQLite lower() only folds ASCII. Keep exact Go lowercasing semantics for
	// non-ASCII search terms by using the in-memory path in that rare case.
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
