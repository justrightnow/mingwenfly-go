package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// Server exposes the REST API.
type Server struct {
	store *store.Store
}

func New(s *store.Store) *Server { return &Server{store: s} }

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/meta/types", s.types)
		r.Post("/accounts", s.createAccount)
		r.Get("/accounts", s.listAccounts)
		r.Delete("/accounts/{id}", s.deleteAccount)
		r.Post("/categories", s.createCategory)
		r.Get("/categories", s.listCategories)
		r.Post("/tags", s.createTag)
		r.Get("/tags", s.listTags)
		r.Post("/budgets", s.createBudget)
		r.Get("/budgets", s.listBudgets)
		r.Post("/transactions", s.createTransaction)
		r.Get("/transactions", s.listTransactions)
		r.Get("/reports/summary", s.summary)
	})
	return r
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) types(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"account_types":     []domain.AccountType{domain.AccountAsset, domain.AccountCash, domain.AccountExpense, domain.AccountRevenue, domain.AccountLiability},
		"transaction_types": []domain.TransactionType{domain.TxWithdrawal, domain.TxDeposit, domain.TxTransfer, domain.TxOpening},
	})
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	var in domain.Account
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.Name == "" || in.Currency == "" {
		writeErr(w, 400, errors.New("name and currency are required"))
		return
	}
	if in.IncludeNetWorth == false && in.Type != domain.AccountExpense && in.Type != domain.AccountRevenue {
		in.IncludeNetWorth = true
	}
	in.Active = true
	out, err := s.store.CreateAccount(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteAccount(r.Context(), id); err != nil {
		writeErr(w, 500, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	var in domain.Category
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, 400, errors.New("name is required"))
		return
	}
	out, err := s.store.CreateCategory(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListCategories(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) createTag(w http.ResponseWriter, r *http.Request) {
	var in domain.Tag
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, 400, errors.New("name is required"))
		return
	}
	out, err := s.store.CreateTag(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTags(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) createBudget(w http.ResponseWriter, r *http.Request) {
	var in domain.BudgetLimit
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.Amount == "" || in.Currency == "" {
		writeErr(w, 400, errors.New("name, amount and currency are required"))
		return
	}
	if _, err := decimal.NewFromString(in.Amount); err != nil {
		writeErr(w, 400, fmt.Errorf("invalid amount: %w", err))
		return
	}
	if in.StartDate.IsZero() {
		in.StartDate = time.Now().UTC().Truncate(24 * time.Hour)
	}
	if in.EndDate.IsZero() {
		in.EndDate = in.StartDate.AddDate(0, 1, 0).Add(-time.Second)
	}
	out, err := s.store.CreateBudget(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) listBudgets(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListBudgets(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, out)
}

type createTransactionRequest struct {
	Type        domain.TransactionType `json:"type"`
	SourceID    string                 `json:"source_id"`
	TargetID    string                 `json:"target_id"`
	Amount      string                 `json:"amount"`
	Currency    string                 `json:"currency"`
	Description string                 `json:"description"`
	Date        string                 `json:"date"`
	CategoryID  string                 `json:"category_id"`
	BudgetID    string                 `json:"budget_id"`
	TagIDs      []string               `json:"tag_ids"`
}

func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	var in createTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if !in.Type.Valid() {
		writeErr(w, 400, errors.New("invalid transaction type"))
		return
	}
	money, err := domain.NewMoney(in.Amount, in.Currency)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	date := time.Now().UTC()
	if in.Date != "" {
		date, err = time.Parse(time.RFC3339, in.Date)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("invalid date: %w", err))
			return
		}
	}

	src, err := s.store.GetAccount(r.Context(), in.SourceID)
	if err != nil {
		writeErr(w, 400, errors.New("source account not found"))
		return
	}
	target, err := s.store.GetAccount(r.Context(), in.TargetID)
	if err != nil {
		writeErr(w, 400, errors.New("target account not found"))
		return
	}
	if src.Currency != money.Currency || target.Currency != money.Currency {
		writeErr(w, 400, errors.New("transaction currency must match both accounts"))
		return
	}

	groupID := uuid.NewString()
	now := time.Now().UTC()
	left := domain.Transaction{ID: uuid.NewString(), GroupID: groupID, Type: in.Type, SourceID: in.SourceID, TargetID: in.TargetID, Amount: money, Description: in.Description, Date: date, CategoryID: in.CategoryID, BudgetID: in.BudgetID, TagIDs: in.TagIDs, CreatedAt: now}
	right := left
	right.ID = uuid.NewString()

	var sourceDelta, targetDelta decimal.Decimal
	switch in.Type {
	case domain.TxWithdrawal, domain.TxTransfer:
		sourceDelta = money.Amount.Neg()
		targetDelta = money.Amount
	case domain.TxDeposit:
		sourceDelta = money.Amount
		targetDelta = money.Amount.Neg()
	case domain.TxOpening:
		sourceDelta = money.Amount
		targetDelta = money.Amount.Neg()
	}

	if err := s.store.CreateTransactions(r.Context(), []domain.Transaction{left, right}); err != nil {
		writeErr(w, 500, err)
		return
	}
	if err := s.store.UpdateBalance(r.Context(), in.SourceID, sourceDelta); err != nil {
		writeErr(w, 500, err)
		return
	}
	if err := s.store.UpdateBalance(r.Context(), in.TargetID, targetDelta); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, []domain.Transaction{left, right})
}

func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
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
	var income, expense decimal.Decimal
	for _, tx := range txs {
		switch tx.Type {
		case domain.TxDeposit:
			income = income.Add(tx.Amount.Amount)
		case domain.TxWithdrawal:
			expense = expense.Add(tx.Amount.Amount)
		}
	}
	writeJSON(w, 200, map[string]any{
		"account_count":     len(accounts),
		"transaction_count": len(txs),
		"income":            income.StringFixed(2),
		"expense":           expense.StringFixed(2),
		"net":               income.Sub(expense).StringFixed(2),
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
