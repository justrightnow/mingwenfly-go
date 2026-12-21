package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/csvio"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
	"github.com/justrightnow/mingwenfly-go/internal/recurrence"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// Server exposes the REST API.
type Server struct {
	store             *store.Store
	webhook           *notify.Webhook
	authStore         auth.Store
	bootstrapEmail    string
	bootstrapPassword string
	uploadDir         string
	version           string
}

func New(s *store.Store) *Server {
	return &Server{store: s, webhook: &notify.Webhook{}, authStore: s, uploadDir: "data/uploads", version: "dev"}
}

// WithVersion sets the build version reported by /healthz.
func (s *Server) WithVersion(version string) *Server {
	if version != "" {
		s.version = version
	}
	return s
}

func (s *Server) WithWebhook(w *notify.Webhook) *Server {
	if w != nil {
		s.webhook = w
	}
	return s
}

// WithBootstrapAuth enables bearer-token authentication. With email/password
// configured, those credentials are accepted as a temporary bootstrap token.
func (s *Server) WithBootstrapAuth(email, password string) *Server {
	s.bootstrapEmail = email
	s.bootstrapPassword = password
	return s
}

func (s *Server) WithUploadDir(dir string) *Server {
	if dir != "" {
		s.uploadDir = dir
	}
	return s
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "version": s.version})
	})
	r.Route("/api/v1", func(r chi.Router) {
		var authMiddleware func(http.Handler) http.Handler
		if s.authEnabled() {
			authMiddleware = auth.Middleware(s.authStore, s.bootstrapEmail, s.bootstrapPassword, true)
		} else {
			authMiddleware = auth.OptionalBootstrap(s.authStore)
		}
		r.Use(authMiddleware)
		r.Use(s.ownerMiddleware)
		r.Get("/meta/types", s.types)
		r.Post("/exchange-rates", s.createExchangeRate)
		r.Get("/exchange-rates", s.listExchangeRates)
		r.Get("/exchange-rates/convert", s.convertCurrency)
		r.Post("/transfers", s.createTransfer)
		r.Post("/attachments", s.uploadAttachment)
		r.Get("/attachments", s.listAttachments)
		r.Get("/attachments/{id}/download", s.downloadAttachment)
		r.Delete("/attachments/{id}", s.deleteAttachment)
		r.Post("/auth/register", s.register)
		r.Post("/auth/login", s.login)
		r.Post("/auth/tokens", s.createAPIToken)
		r.Get("/auth/tokens", s.listAPITokens)
		r.Delete("/auth/tokens/{id}", s.revokeAPIToken)
		r.Post("/auth/totp/setup", s.setupTOTP)
		r.Post("/auth/totp/enable", s.enableTOTP)
		r.Get("/auth/me", s.me)
		r.Get("/users", s.listUsers)
		r.Post("/users", s.createUser)
		r.Put("/users/{id}", s.updateUser)
		r.Delete("/users/{id}", s.deleteUser)
		r.Post("/accounts", s.createAccount)
		r.Get("/accounts", s.listAccounts)
		r.Get("/accounts/{id}", s.getAccount)
		r.Put("/accounts/{id}", s.updateAccount)
		r.Delete("/accounts/{id}", s.deleteAccount)
		r.Post("/accounts/{id}/balance", s.adjustBalance)
		r.Get("/audit-log", s.listAuditLog)
		r.Post("/piggy-banks", s.createPiggyBank)
		r.Get("/piggy-banks", s.listPiggyBanks)
		r.Post("/piggy-banks/{id}/deposit", s.piggyBankDeposit)
		r.Post("/piggy-banks/{id}/withdraw", s.piggyBankWithdraw)
		r.Delete("/accounts/{id}", s.deleteAccount)
		r.Post("/categories", s.createCategory)
		r.Get("/categories", s.listCategories)
		r.Get("/categories/{id}", s.getCategory)
		r.Put("/categories/{id}", s.updateCategory)
		r.Delete("/categories/{id}", s.deleteCategory)
		r.Post("/tags", s.createTag)
		r.Get("/tags", s.listTags)
		r.Get("/tags/{id}", s.getTag)
		r.Put("/tags/{id}", s.updateTag)
		r.Delete("/tags/{id}", s.deleteTag)
		r.Post("/budgets", s.createBudget)
		r.Get("/budgets", s.listBudgets)
		r.Get("/budgets/{id}", s.getBudget)
		r.Put("/budgets/{id}", s.updateBudget)
		r.Delete("/budgets/{id}", s.deleteBudget)
		r.Post("/transactions", s.createTransaction)
		r.Get("/transactions", s.listTransactions)
		r.Post("/transactions/import", s.importTransactions)
		r.Get("/transactions/export", s.exportTransactions)
		r.Get("/transactions/deleted", s.listDeletedTransactions)
		r.Get("/transactions/{id}", s.getTransaction)
		r.Put("/transactions/{id}", s.updateTransaction)
		r.Delete("/transactions/{id}", s.deleteTransaction)
		r.Post("/transactions/{id}/restore", s.restoreTransaction)
		r.Post("/transactions/{id}/reconcile", s.reconcileTransaction)
		r.Get("/transactions/{id}/links", s.getTransactionLinks)
		r.Post("/transaction-links", s.createTransactionLink)
		r.Get("/transaction-links", s.listTransactionLinks)
		r.Delete("/transaction-links/{id}", s.deleteTransactionLink)
		r.Post("/rules", s.createRule)
		r.Get("/rules", s.listRules)
		r.Post("/rules/run", s.runRules)
		r.Post("/rules/test", s.testRule)
		r.Get("/rules/{id}", s.getRule)
		r.Put("/rules/{id}", s.updateRule)
		r.Delete("/rules/{id}", s.deleteRule)
		r.Post("/rule-groups", s.createRuleGroup)
		r.Get("/rule-groups", s.listRuleGroups)
		r.Put("/rule-groups/{id}", s.updateRuleGroup)
		r.Delete("/rule-groups/{id}", s.deleteRuleGroup)
		r.Post("/recurrences", s.createRecurrence)
		r.Get("/recurrences", s.listRecurrences)
		r.Post("/recurrences/run-due", s.runDueRecurrences)
		r.Get("/recurrences/{id}", s.getRecurrence)
		r.Put("/recurrences/{id}", s.updateRecurrence)
		r.Delete("/recurrences/{id}", s.deleteRecurrence)
		r.Post("/recurrences/{id}/run", s.runRecurrence)
		r.Get("/webhooks", s.listWebhooks)
		r.Post("/webhooks", s.createWebhook)
		r.Get("/webhook-events", s.listWebhookEvents)
		r.Get("/webhooks/{id}", s.getWebhook)
		r.Put("/webhooks/{id}", s.updateWebhook)
		r.Delete("/webhooks/{id}", s.deleteWebhook)
		r.Post("/webhooks/{id}/test", s.testWebhook)
		r.Get("/webhooks/{id}/deliveries", s.listWebhookDeliveries)
		r.Post("/webhooks/{id}/deliveries/{deliveryID}/redeliver", s.redeliverWebhook)
		r.Get("/notifications", s.listNotifications)
		r.Post("/notifications/read-all", s.readAllNotifications)
		r.Post("/notifications/{id}/read", s.readNotification)
		r.Delete("/notifications/{id}", s.deleteNotification)
		r.Get("/reports/summary", s.summary)
		r.Get("/reports/categories", s.categoryReport)
		r.Get("/reports/monthly", s.monthlyReport)
		r.Get("/reports/budgets", s.budgetReport)
		r.Get("/available-budgets", s.availableBudgets)
		r.Get("/reports/accounts", s.accountReport)
		r.Get("/reports/tags", s.tagReport)
		r.Get("/reports/net-worth", s.netWorthReport)
		r.Get("/ledger/check", s.ledgerCheck)
		r.Post("/ledger/repair", s.ledgerRepair)
	})
	return r
}

func (s *Server) authEnabled() bool {
	if s.bootstrapEmail != "" && s.bootstrapPassword != "" {
		return true
	}
	return s.store.AuthRequired()
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Email == "" || len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, errors.New("email and password (at least 8 characters) are required"))
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	first := !s.store.HasUsers()
	role := "user"
	if first {
		role = "admin"
	}
	id, err := s.store.CreateUser(r.Context(), in.Email, hash, role)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if first {
		_ = s.store.ClaimUnownedData(r.Context(), id)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "email": in.Email, "role": role})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	userID, hash, role, err := s.store.UserByEmail(r.Context(), in.Email)
	if err != nil || !auth.VerifyPassword(hash, in.Password) {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid email or password"))
		return
	}
	secret, totpEnabled, err := s.store.UserTOTP(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if totpEnabled {
		var totpIn struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&totpIn); err != nil || !auth.VerifyTOTP(secret, totpIn.Code) {
			writeErr(w, http.StatusUnauthorized, errors.New("invalid or missing TOTP code"))
			return
		}
	}
	token, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := s.store.CreateToken(r.Context(), userID, "login", auth.HashToken(token)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "token_type": "Bearer", "role": role, "user_id": userID})
}

func (s *Server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	token, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := s.store.CreateToken(r.Context(), p.ID, in.Name, auth.HashToken(token)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "token_type": "Bearer", "name": in.Name})
}

func (s *Server) listAPITokens(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	out, err := s.store.ListTokens(r.Context(), p.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	if err := s.store.RevokeToken(r.Context(), p.ID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setupTOTP(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.SetTOTPSecret(r.Context(), p.ID, secret, false); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "enabled": false})
}

func (s *Server) enableTOTP(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	secret, _, err := s.store.UserTOTP(r.Context(), p.ID)
	if err != nil || !auth.VerifyTOTP(secret, in.Code) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid TOTP code"))
		return
	}
	if err := s.store.SetTOTPSecret(r.Context(), p.ID, secret, true); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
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

func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FromID      string `json:"from_id"`
		ToID        string `json:"to_id"`
		Amount      string `json:"amount"`
		Currency    string `json:"currency"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.FromID == "" || in.ToID == "" || in.Amount == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("from_id, to_id, amount and currency are required"))
		return
	}
	amount, err := decimal.NewFromString(in.Amount)
	if err != nil || amount.LessThanOrEqual(decimal.Zero) {
		writeErr(w, http.StatusBadRequest, errors.New("amount must be a positive decimal"))
		return
	}
	if err := s.store.TransferBetweenAccounts(r.Context(), in.FromID, in.ToID, amount); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	from, err := s.store.GetAccount(r.Context(), in.FromID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	to, err := s.store.GetAccount(r.Context(), in.ToID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"from": from, "to": to, "amount": amount.StringFixed(2), "currency": in.Currency, "description": in.Description})
}

func (s *Server) createExchangeRate(w http.ResponseWriter, r *http.Request) {
	var in domain.ExchangeRate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpsertExchangeRate(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listExchangeRates(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListExchangeRates(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) convertCurrency(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	amount, err := decimal.NewFromString(q.Get("amount"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid amount"))
		return
	}
	source, target := strings.ToUpper(q.Get("source")), strings.ToUpper(q.Get("target"))
	if source == "" || target == "" {
		writeErr(w, http.StatusBadRequest, errors.New("source and target are required"))
		return
	}
	date := time.Now().UTC()
	if raw := q.Get("date"); raw != "" {
		date, err = time.Parse("2006-01-02", raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("invalid date"))
			return
		}
	}
	rate, err := s.store.GetExchangeRate(r.Context(), source, target, date)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("exchange rate not found"))
		return
	}
	factor, err := decimal.NewFromString(rate.Rate)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	result := amount.Mul(factor)
	writeJSON(w, http.StatusOK, map[string]any{
		"amount": amount.String(), "source": source, "target": target,
		"rate": rate.Rate, "date": date.Format("2006-01-02"), "converted": result.StringFixed(2),
	})
}

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	objectType := r.URL.Query().Get("object_type")
	objectID := r.URL.Query().Get("object_id")
	if objectType == "" || objectID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("object_type and object_id are required"))
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("file is required"))
		return
	}
	defer file.Close()
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	id := uuid.NewString()
	storagePath := filepath.Join(s.uploadDir, id)
	out, err := os.Create(storagePath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	size, err := io.Copy(out, file)
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("failed to store attachment"))
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	a, err := s.store.CreateAttachment(r.Context(), domain.Attachment{
		ID: id, ObjectType: objectType, ObjectID: objectID, Filename: filepath.Base(header.Filename),
		ContentType: contentType, Size: size,
	}, storagePath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request) {
	objectType, objectID := r.URL.Query().Get("object_type"), r.URL.Query().Get("object_id")
	if objectType == "" || objectID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("object_type and object_id are required"))
		return
	}
	out, err := s.store.ListAttachments(r.Context(), objectType, objectID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	a, path, err := s.store.GetAttachment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", a.Filename))
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	path, err := s.store.DeleteAttachment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	_ = os.Remove(path)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) types(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"account_types":     []domain.AccountType{domain.AccountAsset, domain.AccountCash, domain.AccountExpense, domain.AccountRevenue, domain.AccountLiability, domain.AccountDebt, domain.AccountLoan, domain.AccountMortgage, domain.AccountCreditCard},
		"transaction_types": []domain.TransactionType{domain.TxWithdrawal, domain.TxDeposit, domain.TxTransfer, domain.TxOpening, domain.TxReconciliation},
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
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Account) bool {
		switch opts.sort {
		case "balance":
			da, _ := decimal.NewFromString(a.Balance)
			db, _ := decimal.NewFromString(b.Balance)
			return da.LessThan(db)
		case "created_at":
			return a.CreatedAt.Before(b.CreatedAt)
		case "type":
			return string(a.Type) < string(b.Type)
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	match := func(a domain.Account) bool {
		hay := strings.ToLower(a.Name + " " + string(a.Type) + " " + a.Currency)
		return strings.Contains(hay, opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAccount(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) {
	current, err := s.store.GetAccount(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in domain.Account
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.Name == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name and currency are required"))
		return
	}
	in.ID = current.ID
	in.Balance = current.Balance
	in.CreatedAt = current.CreatedAt
	if !in.Type.Valid() {
		writeErr(w, http.StatusBadRequest, errors.New("invalid account type"))
		return
	}
	out, err := s.store.UpdateAccount(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getCategory(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetCategory(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	var in domain.Category
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := s.store.UpdateCategory(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteCategory(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getTag(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetTag(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateTag(w http.ResponseWriter, r *http.Request) {
	var in domain.Tag
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := s.store.UpdateTag(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteTag(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTag(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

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
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteBudget(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteBudget(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type ruleRequest struct {
	Name           string               `json:"name"`
	Field          string               `json:"field"`
	Operator       string               `json:"operator"`
	Value          string               `json:"value"`
	ActionField    string               `json:"action_field"`
	ActionValue    string               `json:"action_value"`
	Enabled        *bool                `json:"enabled"`
	Priority       int                  `json:"priority"`
	RuleGroupID    string               `json:"rule_group_id"`
	StopProcessing bool                 `json:"stop_processing"`
	AnyTrigger     bool                 `json:"any_trigger"`
	Triggers       []domain.RuleTrigger `json:"triggers"`
	Actions        []domain.RuleAction  `json:"actions"`
}

func (in ruleRequest) toRule(base domain.Rule) domain.Rule {
	out := base
	if in.Name != "" {
		out.Name = strings.TrimSpace(in.Name)
	}
	if in.Field != "" || in.Operator != "" || in.Value != "" {
		out.Field, out.Operator, out.Value = in.Field, in.Operator, in.Value
	}
	if in.ActionField != "" || in.ActionValue != "" {
		out.ActionField, out.ActionValue = in.ActionField, in.ActionValue
	}
	if in.Enabled != nil {
		out.Enabled = *in.Enabled
	}
	if in.Priority != 0 {
		out.Priority = in.Priority
	}
	if in.RuleGroupID != "" {
		out.RuleGroupID = in.RuleGroupID
	}
	if in.StopProcessing {
		out.StopProcessing = true
	}
	if in.AnyTrigger {
		out.AnyTrigger = true
	}
	if len(in.Triggers) > 0 {
		out.Triggers = in.Triggers
	}
	if len(in.Actions) > 0 {
		out.Actions = in.Actions
	}
	return rules.Normalize(out)
}

func (s *Server) validateRuleGroup(ctx context.Context, groupID string) error {
	if groupID == "" {
		return nil
	}
	groups, err := s.store.ListRuleGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g.ID == groupID {
			return nil
		}
	}
	return errors.New("rule_group_id does not exist")
}

func (s *Server) activeRules(ctx context.Context) ([]domain.Rule, error) {
	ruleList, err := s.store.ListRules(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := s.store.ListRuleGroups(ctx)
	if err != nil {
		return ruleList, nil
	}
	inactive := make(map[string]bool)
	for _, g := range groups {
		if !g.Active {
			inactive[g.ID] = true
		}
	}
	out := make([]domain.Rule, 0, len(ruleList))
	for _, r := range ruleList {
		if r.RuleGroupID != "" && inactive[r.RuleGroupID] {
			continue
		}
		out = append(out, rules.Normalize(r))
	}
	return out, nil
}

func (s *Server) getRule(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetRule(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, rules.Normalize(out))
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	current, err := s.store.GetRule(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in ruleRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	next := in.toRule(current)
	next.ID = id
	if err := s.validateRuleGroup(r.Context(), next.RuleGroupID); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := rules.Validate(next); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpdateRule(r.Context(), next)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRule(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getRecurrence(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetRecurrence(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeRecurrenceBody(r *http.Request, base domain.Recurrence) (domain.Recurrence, error) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return base, err
	}
	clearUntil := false
	for _, field := range []string{"start_date", "next_date", "repeat_until"} {
		value, ok := raw[field]
		if !ok {
			continue
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			if field == "repeat_until" {
				clearUntil = true
			}
			delete(raw, field)
			continue
		}
		if t, err := time.Parse("2006-01-02", text); err == nil {
			text = t.Format(time.RFC3339)
		}
		encoded, _ := json.Marshal(text)
		raw[field] = encoded
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return base, err
	}
	if err := json.Unmarshal(data, &base); err != nil {
		return base, err
	}
	if clearUntil {
		base.RepeatUntil = time.Time{}
	}
	return base, nil
}

func (s *Server) updateRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in, err := s.store.GetRecurrence(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	in, err = decodeRecurrenceBody(r, in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.ID = id
	in = recurrence.Normalize(in)
	if err := recurrence.Validate(in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpdateRecurrence(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRecurrence(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRecurrence(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Category) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) }
	match := func(c domain.Category) bool { return strings.Contains(strings.ToLower(c.Name), opts.search) }
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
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
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Tag) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) }
	match := func(t domain.Tag) bool { return strings.Contains(strings.ToLower(t.Name), opts.search) }
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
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

// rolloverBudget advances an expired auto-budget to its current period and
// resets its amount to the configured auto-budget amount.
func (s *Server) rolloverBudget(ctx context.Context, b domain.BudgetLimit) domain.BudgetLimit {
	if b.AutoBudgetType != "reset" || !b.Active || b.EndDate.IsZero() {
		return b
	}
	now := time.Now().UTC()
	if !b.EndDate.Before(now) {
		return b
	}
	for i := 0; i < 5000 && b.EndDate.Before(now); i++ {
		b.StartDate, b.EndDate = nextBudgetPeriod(b.EndDate, b.AutoBudgetPeriod)
	}
	if b.AutoBudgetAmount != "" {
		b.Amount = b.AutoBudgetAmount
	}
	if updated, err := s.store.UpdateBudget(ctx, b); err == nil {
		return updated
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

type transactionInput struct {
	Type        domain.TransactionType
	SourceID    string
	TargetID    string
	Amount      string
	Currency    string
	Description string
	Date        time.Time
	CategoryID  string
	BudgetID    string
	TagIDs      []string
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

// createTransactionInternal is shared by the API, CSV import, and recurrences
// so every path applies the same validation, rules, and balance updates.
// Requests with splits create one balanced journal pair per split inside a
// single transaction group.
func (s *Server) createTransactionInternal(ctx context.Context, in createTransactionRequest) (transactionResult, int, error) {
	if !in.Type.Valid() {
		return transactionResult{}, http.StatusBadRequest, errors.New("invalid transaction type")
	}
	date := time.Now().UTC()
	var err error
	if in.Date != "" {
		date, err = time.Parse(time.RFC3339, in.Date)
		if err != nil {
			return transactionResult{}, http.StatusBadRequest, fmt.Errorf("invalid date: %w", err)
		}
	}
	if len(in.Splits) == 1 {
		return transactionResult{}, http.StatusBadRequest, errors.New("splits must contain at least 2 entries")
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
				return transactionResult{}, http.StatusBadRequest, fmt.Errorf("split %d: amount is required", i+1)
			}
			currency := sp.Currency
			if currency == "" {
				currency = in.Currency
			}
			money, err := domain.NewMoney(amount, currency)
			if err != nil {
				return transactionResult{}, http.StatusBadRequest, fmt.Errorf("split %d: %w", i+1, err)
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
			return transactionResult{}, http.StatusBadRequest, err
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
			return transactionResult{}, http.StatusBadRequest, errors.New("source account not found")
		}
		target, err := s.store.GetAccount(ctx, sp.TargetID)
		if err != nil {
			return transactionResult{}, http.StatusBadRequest, errors.New("target account not found")
		}
		if err := ledger.ValidateMovement(in.Type, src, target, sp.Amount.Amount, sp.Amount.Currency); err != nil {
			if len(specs) > 1 {
				return transactionResult{}, http.StatusBadRequest, fmt.Errorf("split %d: %w", i+1, err)
			}
			return transactionResult{}, http.StatusBadRequest, err
		}
		left := domain.Transaction{
			ID: uuid.NewString(), GroupID: groupID, Type: in.Type, SourceID: sp.SourceID, TargetID: sp.TargetID,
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

	if err := s.store.CreateTransactions(ctx, lines); err != nil {
		return transactionResult{}, http.StatusInternalServerError, err
	}
	for accountID, delta := range deltas {
		if err := s.store.UpdateBalance(ctx, accountID, delta); err != nil {
			return transactionResult{}, http.StatusInternalServerError, err
		}
	}

	first := lines[0]
	eventAmount := first.Amount.String()
	if len(specs) > 1 {
		eventAmount = total.StringFixed(2)
	}
	s.dispatchEvent(ctx, "transaction.created", map[string]any{
		"group_id":    groupID,
		"type":        string(first.Type),
		"source_id":   first.SourceID,
		"target_id":   first.TargetID,
		"amount":      eventAmount,
		"currency":    first.Amount.Currency,
		"description": first.Description,
		"date":        first.Date.Format(time.RFC3339),
		"category_id": first.CategoryID,
		"budget_id":   first.BudgetID,
		"splits":      len(specs),
	})
	if len(budgetIDs) > 0 {
		if txs, err := s.store.ListTransactions(ctx); err == nil {
			for budgetID := range budgetIDs {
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
	return transactionResult{Transactions: lines, GroupID: groupID}, http.StatusCreated, nil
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
	actor := s.actor(r)
	_ = s.store.CreateAuditEntry(r.Context(), actor, "transaction.created", "transaction_group", result.GroupID, in.Description)
	writeJSON(w, status, result.Transactions)
}

func (s *Server) listAuditLog(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListAuditEntries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) createPiggyBank(w http.ResponseWriter, r *http.Request) {
	var in domain.PiggyBank
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.AccountID == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name, account_id and currency are required"))
		return
	}
	if in.TargetAmount != "" {
		if _, err := decimal.NewFromString(in.TargetAmount); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid target_amount: %w", err))
			return
		}
	}
	in.Active = true
	out, err := s.store.CreatePiggyBank(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listPiggyBanks(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListPiggyBanks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) piggyBankDeposit(w http.ResponseWriter, r *http.Request) {
	s.piggyBankMove(w, r, true)
}
func (s *Server) piggyBankWithdraw(w http.ResponseWriter, r *http.Request) {
	s.piggyBankMove(w, r, false)
}

func (s *Server) piggyBankMove(w http.ResponseWriter, r *http.Request, deposit bool) {
	id := chi.URLParam(r, "id")
	var in struct {
		Amount string `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	delta, err := decimal.NewFromString(in.Amount)
	if err != nil || delta.LessThanOrEqual(decimal.Zero) {
		writeErr(w, http.StatusBadRequest, errors.New("amount must be a positive decimal"))
		return
	}
	banks, err := s.store.ListPiggyBanks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var bank *domain.PiggyBank
	for i := range banks {
		if banks[i].ID == id {
			bank = &banks[i]
			break
		}
	}
	if bank == nil {
		writeErr(w, http.StatusNotFound, errors.New("piggy bank not found"))
		return
	}
	// A piggy bank is a reservation inside its linked account. Deposits move
	// funds from the account to the reservation; withdrawals release them back.
	accountDelta := delta.Neg()
	if !deposit {
		accountDelta = delta
	}
	if err := s.store.UpdateBalance(r.Context(), bank.AccountID, accountDelta); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	signed := delta
	if !deposit {
		signed = delta.Neg()
	}
	out, err := s.store.UpdatePiggyBankAmount(r.Context(), id, signed)
	if err != nil {
		_ = s.store.UpdateBalance(r.Context(), bank.AccountID, accountDelta.Neg())
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) adjustBalance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in struct {
		Amount string `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	delta, err := decimal.NewFromString(in.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid amount: %w", err))
		return
	}
	if err := s.store.UpdateBalance(r.Context(), id, delta); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	a, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) getTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.store.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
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
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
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
	all, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Update the selected movement pair (both mirrored lines). Other splits in
	// the same group keep their own metadata.
	for _, line := range all {
		if line.GroupID != tx.GroupID || line.PairKey() != oldPairKey {
			continue
		}
		line.Description, line.CategoryID, line.BudgetID = tx.Description, tx.CategoryID, tx.BudgetID
		line.Notes, line.Cleared, line.Reconciled = tx.Notes, tx.Cleared, tx.Reconciled
		if err := s.store.UpdateTransactionMetadata(r.Context(), line); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if in.TagIDs != nil {
			if err := s.store.ReplaceTransactionTags(r.Context(), line.ID, tx.TagIDs); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
		}
	}
	updated, err := s.store.GetTransaction(r.Context(), tx.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if links, err := s.store.ListTransactionLinks(r.Context(), updated.ID, ""); err == nil {
		updated.Links = links
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) reconcileTransaction(w http.ResponseWriter, r *http.Request) {
	tx, err := s.store.GetTransaction(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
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
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTransaction(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) restoreTransaction(w http.ResponseWriter, r *http.Request) {
	if err := s.store.RestoreTransaction(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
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

func (s *Server) createRuleGroup(w http.ResponseWriter, r *http.Request) {
	var in domain.RuleGroup
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.Active = true
	out, err := s.store.CreateRuleGroup(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listRuleGroups(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListRuleGroups(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateRuleGroup(w http.ResponseWriter, r *http.Request) {
	var in domain.RuleGroup
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := s.store.UpdateRuleGroup(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRuleGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRuleGroup(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	q := r.URL.Query()
	out = filterTransactions(out, q)
	opts := parseListOptions(q)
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

type importSummary struct {
	TotalRows            int              `json:"total_rows"`
	ImportedTransactions int              `json:"imported_transactions"`
	ImportedJournalLines int              `json:"imported_journal_lines"`
	SkippedDuplicates    int              `json:"skipped_duplicates"`
	CreatedCategories    []string         `json:"created_categories"`
	CreatedTags          []string         `json:"created_tags"`
	Errors               []map[string]any `json:"errors"`
}

func transactionFingerprint(typ domain.TransactionType, sourceID, targetID, amount, currency string, date time.Time, description string) string {
	dec, err := decimal.NewFromString(amount)
	if err != nil {
		dec = decimal.Zero
	}
	return strings.Join([]string{
		string(typ), sourceID, targetID, dec.StringFixed(2), strings.ToUpper(currency),
		date.UTC().Format("2006-01-02"), strings.TrimSpace(description),
	}, "|")
}

func (s *Server) importTransactions(w http.ResponseWriter, r *http.Request) {
	payload, err := readBodyLimited(r, 8<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	records, err := csvio.Parse(bytes.NewReader(payload))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	tags, err := s.store.ListTags(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	budgets, err := s.store.ListBudgets(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	existing, err := s.store.ListTransactions(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	allowDuplicates := false
	if raw := strings.ToLower(r.URL.Query().Get("allow_duplicates")); raw == "1" || raw == "true" || raw == "yes" {
		allowDuplicates = true
	}

	accountByID := map[string]bool{}
	accountByName := map[string]string{}
	for _, a := range accounts {
		accountByID[a.ID] = true
		accountByName[strings.ToLower(strings.TrimSpace(a.Name))] = a.ID
	}
	categoryByID := map[string]bool{}
	categoryByName := map[string]string{}
	for _, c := range categories {
		categoryByID[c.ID] = true
		categoryByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}
	tagByID := map[string]bool{}
	tagByName := map[string]string{}
	for _, t := range tags {
		tagByID[t.ID] = true
		tagByName[strings.ToLower(strings.TrimSpace(t.Name))] = t.ID
	}
	budgetByID := map[string]bool{}
	budgetByName := map[string]string{}
	for _, b := range budgets {
		budgetByID[b.ID] = true
		budgetByName[strings.ToLower(strings.TrimSpace(b.Name))] = b.ID
	}
	seenFingerprints := map[string]bool{}
	existingExternalIDs := map[string]bool{}
	seenPairs := map[string]bool{}
	for _, tx := range existing {
		if seenPairs[tx.PairKey()] {
			continue
		}
		seenPairs[tx.PairKey()] = true
		seenFingerprints[transactionFingerprint(tx.Type, tx.SourceID, tx.TargetID, tx.Amount.Amount.StringFixed(2), tx.Amount.Currency, tx.Date, tx.Description)] = true
		if tx.ExternalID != "" {
			existingExternalIDs[tx.ExternalID] = true
		}
	}
	resolveAccount := func(value string) (string, error) {
		value = strings.TrimSpace(value)
		if accountByID[value] {
			return value, nil
		}
		if id, ok := accountByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		return "", fmt.Errorf("unknown account %q", value)
	}
	resolveCategory := func(value string, created *[]string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if categoryByID[value] {
			return value, nil
		}
		if id, ok := categoryByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		cat, err := s.store.CreateCategory(ctx, domain.Category{Name: value})
		if err != nil {
			return "", err
		}
		categoryByID[cat.ID] = true
		categoryByName[strings.ToLower(value)] = cat.ID
		*created = append(*created, cat.Name)
		return cat.ID, nil
	}
	resolveTag := func(value string, created *[]string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if tagByID[value] {
			return value, nil
		}
		if id, ok := tagByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		tag, err := s.store.CreateTag(ctx, domain.Tag{Name: value})
		if err != nil {
			return "", err
		}
		tagByID[tag.ID] = true
		tagByName[strings.ToLower(value)] = tag.ID
		*created = append(*created, tag.Name)
		return tag.ID, nil
	}
	resolveBudget := func(value string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if budgetByID[value] {
			return value, nil
		}
		if id, ok := budgetByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		return "", fmt.Errorf("unknown budget %q", value)
	}

	summary := importSummary{
		TotalRows: len(records), CreatedCategories: []string{}, CreatedTags: []string{}, Errors: []map[string]any{},
	}
	for _, rec := range records {
		sourceID, err := resolveAccount(rec.SourceID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		targetID, err := resolveAccount(rec.TargetID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		date, err := recordDateValue(rec.Date)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		typ := domain.TransactionType(rec.Type)
		fingerprint := transactionFingerprint(typ, sourceID, targetID, rec.Amount, rec.Currency, date, rec.Description)
		if !allowDuplicates {
			if seenFingerprints[fingerprint] || (rec.ExternalID != "" && existingExternalIDs[rec.ExternalID]) {
				summary.SkippedDuplicates++
				continue
			}
		}
		categoryID, err := resolveCategory(rec.CategoryID, &summary.CreatedCategories)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		budgetID, err := resolveBudget(rec.BudgetID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		tagIDs := make([]string, 0, len(rec.Tags))
		for _, name := range rec.Tags {
			tagID, err := resolveTag(name, &summary.CreatedTags)
			if err != nil {
				summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
				continue
			}
			tagIDs = append(tagIDs, tagID)
		}
		in := createTransactionRequest{
			Type: typ, SourceID: sourceID, TargetID: targetID, Amount: rec.Amount,
			Currency: rec.Currency, Description: rec.Description, Date: date.Format(time.RFC3339),
			CategoryID: categoryID, BudgetID: budgetID, TagIDs: tagIDs, ExternalID: rec.ExternalID,
			Notes: rec.Notes, Cleared: rec.Cleared, Reconciled: rec.Reconciled,
		}
		if _, status, err := s.createTransactionInternal(ctx, in); err != nil {
			msg := err.Error()
			if status == 0 {
				status = http.StatusInternalServerError
			}
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": msg})
			continue
		}
		summary.ImportedTransactions++
		summary.ImportedJournalLines += 2
		seenFingerprints[fingerprint] = true
		if rec.ExternalID != "" {
			existingExternalIDs[rec.ExternalID] = true
		}
	}
	writeJSON(w, http.StatusCreated, summary)
}

func recordDateValue(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", raw)
}

func (s *Server) exportTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactions(txs, r.URL.Query())
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mingwenfly-transactions.csv"`)
	w.WriteHeader(200)
	_ = csvio.Export(w, txs)
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	var in ruleRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	base := domain.Rule{Enabled: true}
	rule := in.toRule(base)
	if err := s.validateRuleGroup(r.Context(), rule.RuleGroupID); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := rules.Validate(rule); err != nil {
		writeErr(w, 400, err)
		return
	}
	out, err := s.store.CreateRule(r.Context(), rule)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, rules.Normalize(out))
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListRules(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	out := make([]domain.Rule, 0, len(items))
	for _, item := range items {
		out = append(out, rules.Normalize(item))
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Rule) bool {
		switch opts.sort {
		case "priority":
			return a.Priority < b.Priority
		case "enabled":
			return !a.Enabled && b.Enabled
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	match := func(rule domain.Rule) bool {
		return strings.Contains(strings.ToLower(rule.Name+" "+rule.Field+" "+rule.Value+" "+rule.ActionValue), opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) testRule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rule domain.Rule        `json:"rule"`
		TX   domain.Transaction `json:"transaction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := rules.Validate(in.Rule); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, rules.Apply(in.TX, []domain.Rule{in.Rule}))
}

func (s *Server) runRules(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RuleID string `json:"rule_id"`
		DryRun bool   `json:"dry_run"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	if r.URL.Query().Get("dry_run") == "true" {
		in.DryRun = true
	}
	if r.URL.Query().Get("rule_id") != "" {
		in.RuleID = r.URL.Query().Get("rule_id")
	}

	var ruleList []domain.Rule
	if in.RuleID != "" {
		rule, err := s.store.GetRule(r.Context(), in.RuleID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ruleList = []domain.Rule{rules.Normalize(rule)}
	} else {
		var err error
		ruleList, err = s.activeRules(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	groups := make(map[string][]domain.Transaction)
	order := make([]string, 0)
	for _, tx := range txs {
		key := tx.PairKey()
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], tx)
	}
	type change struct {
		GroupID    string   `json:"group_id"`
		Before     string   `json:"before_description"`
		After      string   `json:"after_description"`
		CategoryID string   `json:"category_id"`
		BudgetID   string   `json:"budget_id"`
		TagIDs     []string `json:"tag_ids,omitempty"`
		Cleared    bool     `json:"cleared"`
	}
	changes := make([]change, 0)
	updatedGroups := 0
	updatedLines := 0
	for _, key := range order {
		lines := groups[key]
		primary := lines[0]
		updated := rules.Apply(primary, ruleList)
		changed := updated.Description != primary.Description ||
			updated.CategoryID != primary.CategoryID ||
			updated.BudgetID != primary.BudgetID ||
			updated.Notes != primary.Notes ||
			updated.Cleared != primary.Cleared ||
			!sameTags(updated.TagIDs, primary.TagIDs)
		if !changed {
			continue
		}
		changes = append(changes, change{
			GroupID: primary.GroupID, Before: primary.Description, After: updated.Description,
			CategoryID: updated.CategoryID, BudgetID: updated.BudgetID, TagIDs: updated.TagIDs, Cleared: updated.Cleared,
		})
		if in.DryRun {
			continue
		}
		for _, line := range lines {
			line.Description = updated.Description
			line.CategoryID = updated.CategoryID
			line.BudgetID = updated.BudgetID
			line.Notes = updated.Notes
			line.Cleared = updated.Cleared
			line.TagIDs = append([]string(nil), updated.TagIDs...)
			if err := s.store.UpdateTransactionMetadata(r.Context(), line); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			if err := s.store.ReplaceTransactionTags(r.Context(), line.ID, line.TagIDs); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			updatedLines++
		}
		updatedGroups++
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dry_run":        in.DryRun,
		"matched_groups": len(changes),
		"updated_groups": updatedGroups,
		"updated_lines":  updatedLines,
		"changes":        changes,
	})
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, v := range a {
		set[v] = true
	}
	for _, v := range b {
		if !set[v] {
			return false
		}
	}
	return true
}

func (s *Server) createRecurrence(w http.ResponseWriter, r *http.Request) {
	in, err := decodeRecurrenceBody(r, domain.Recurrence{})
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.StartDate.IsZero() {
		in.StartDate = time.Now().UTC().Truncate(24 * time.Hour)
	}
	if in.NextDate.IsZero() {
		in.NextDate = in.StartDate
	}
	in = recurrence.Normalize(in)
	if err := recurrence.Validate(in); err != nil {
		writeErr(w, 400, err)
		return
	}
	in.Active = true
	out, err := s.store.CreateRecurrence(r.Context(), in)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *Server) listRecurrences(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListRecurrences(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Recurrence) bool {
		switch opts.sort {
		case "name":
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "start_date":
			return a.StartDate.Before(b.StartDate)
		case "amount":
			da, _ := decimal.NewFromString(a.Amount)
			db, _ := decimal.NewFromString(b.Amount)
			return da.LessThan(db)
		default:
			return a.NextDate.Before(b.NextDate)
		}
	}
	match := func(rec domain.Recurrence) bool {
		return strings.Contains(strings.ToLower(rec.Name+" "+rec.Description), opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

type recurrenceRunResult struct {
	RecurrenceID         string               `json:"recurrence_id"`
	Name                 string               `json:"name"`
	Date                 time.Time            `json:"date"`
	GroupID              string               `json:"group_id"`
	NextDate             time.Time            `json:"next_date"`
	RemainingRepetitions int                  `json:"remaining_repetitions"`
	Active               bool                 `json:"active"`
	Transactions         []domain.Transaction `json:"transactions,omitempty"`
}

// executeRecurrence creates the transaction for the recurrence's next date and
// advances its schedule.
func (s *Server) executeRecurrence(ctx context.Context, r *http.Request, rec domain.Recurrence) (recurrenceRunResult, domain.Recurrence, error) {
	if err := recurrence.CanRun(rec); err != nil {
		return recurrenceRunResult{}, rec, err
	}
	runDate := rec.NextDate
	in := createTransactionRequest{
		Type: rec.Type, SourceID: rec.SourceID, TargetID: rec.TargetID, Amount: rec.Amount,
		Currency: rec.Currency, Description: rec.Description, Date: runDate.Format(time.RFC3339),
		CategoryID: rec.CategoryID, RecurrenceID: rec.ID,
	}
	result, status, err := s.createTransactionInternal(ctx, in)
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		return recurrenceRunResult{}, rec, err
	}
	next, remaining, active := recurrence.Advance(rec)
	rec.NextDate = next
	rec.RemainingRepetitions = remaining
	rec.Active = active
	if _, err := s.store.UpdateRecurrence(ctx, rec); err != nil {
		return recurrenceRunResult{}, rec, err
	}
	s.dispatchEvent(ctx, "recurrence.executed", map[string]any{
		"recurrence_id":         rec.ID,
		"name":                  rec.Name,
		"group_id":              result.GroupID,
		"date":                  runDate.Format(time.RFC3339),
		"next_date":             next.Format(time.RFC3339),
		"remaining_repetitions": remaining,
		"active":                active,
	})
	s.createNotification(ctx, "Recurrence executed: "+rec.Name,
		fmt.Sprintf("Created transaction of %s %s; next date %s", rec.Amount, rec.Currency, next.Format("2006-01-02")), "info")
	_ = s.store.CreateAuditEntry(ctx, s.actor(r), "recurrence.executed", "recurrence", rec.ID, next.Format(time.RFC3339))
	out := recurrenceRunResult{
		RecurrenceID: rec.ID, Name: rec.Name, Date: runDate, GroupID: result.GroupID,
		NextDate: next, RemainingRepetitions: remaining, Active: active, Transactions: result.Transactions,
	}
	return out, rec, nil
}

func (s *Server) runRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, err := s.store.GetRecurrence(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("recurrence not found"))
		return
	}
	if err := recurrence.CanRun(rec); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	res, _, err := s.executeRecurrence(r.Context(), r, rec)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": true, "next_date": res.NextDate, "remaining_repetitions": res.RemainingRepetitions,
		"active": res.Active, "transactions": res.Transactions,
	})
}

func (s *Server) runDueRecurrences(w http.ResponseWriter, r *http.Request) {
	asOf := time.Now().UTC()
	if raw := r.URL.Query().Get("as_of"); raw != "" {
		parsed, err := parseDateParam(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("as_of must be YYYY-MM-DD or RFC3339"))
			return
		}
		asOf = parsed
	} else {
		var body struct {
			AsOf string `json:"as_of"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.AsOf != "" {
				parsed, err := parseDateParam(body.AsOf)
				if err != nil {
					writeErr(w, http.StatusBadRequest, errors.New("as_of must be YYYY-MM-DD or RFC3339"))
					return
				}
				asOf = parsed
			}
		}
	}
	items, err := s.store.ListRecurrences(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	const maxRuns = 500
	var results []recurrenceRunResult
	failures := []map[string]any{}
	executed := 0
	for _, rec := range items {
		for executed < maxRuns {
			if err := recurrence.CanRun(rec); err != nil {
				break
			}
			if rec.NextDate.After(asOf) {
				break
			}
			res, updated, err := s.executeRecurrence(r.Context(), r, rec)
			if err != nil {
				failures = append(failures, map[string]any{"recurrence_id": rec.ID, "name": rec.Name, "error": err.Error()})
				break
			}
			results = append(results, res)
			rec = updated
			executed++
		}
		if executed >= maxRuns {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of": asOf, "executed": executed, "results": results, "failures": failures,
	})
}

func (s *Server) actor(r *http.Request) string {
	if p, ok := auth.FromContext(r.Context()); ok {
		return p.ID
	}
	return ""
}

func readBodyLimited(r *http.Request, limit int64) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, limit))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
