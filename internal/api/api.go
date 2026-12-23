package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// Server exposes the REST API.
type Server struct {
	store                *store.Store
	webhook              *notify.Webhook
	authStore            auth.Store
	bootstrapEmail       string
	bootstrapPassword    string
	uploadDir            string
	version              string
	mailKey              []byte
	mailFetcher          mailbox.Fetcher
	mailSyncMu           *sync.Mutex
	mailOAuth            *mailoauth.Client
	mailOAuthFrontendURL string
}

func New(s *store.Store) *Server {
	return &Server{
		store: s, webhook: &notify.Webhook{}, authStore: s, uploadDir: "data/uploads", version: "dev",
		mailFetcher: mailbox.NewIMAPFetcher(),
		mailSyncMu:  &sync.Mutex{},
		mailOAuth:   mailoauth.New(mailoauth.DefaultConfig("", "", "", "", "")),
	}
}

// withStore returns a shallow Server copy bound to a scoped Store. It is used
// by background jobs that operate on behalf of one owner.
func (s *Server) withStore(st *store.Store) *Server {
	clone := *s
	clone.store = st
	return &clone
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
//
// Deprecated: prefer registering a user via /api/v1/auth/register and using
// /api/v1/auth/login. The bootstrap token remains available until v1.0.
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

// WithMailKey sets the key used to encrypt stored mailbox passwords.
func (s *Server) WithMailKey(key []byte) *Server {
	s.mailKey = append([]byte(nil), key...)
	return s
}

// WithMailFetcher overrides the IMAP fetcher (used by tests).
func (s *Server) WithMailFetcher(fetcher mailbox.Fetcher) *Server {
	if fetcher != nil {
		s.mailFetcher = fetcher
	}
	return s
}

// WithMailOAuthConfig configures Gmail/Outlook OAuth client credentials and
// endpoints. Tests can point the provider endpoints at httptest servers.
func (s *Server) WithMailOAuthConfig(cfg mailoauth.Config) *Server {
	s.mailOAuth = mailoauth.New(cfg)
	return s
}

// WithMailOAuthFrontendURL sets the SPA base URL used after the OAuth callback.
func (s *Server) WithMailOAuthFrontendURL(url string) *Server {
	s.mailOAuthFrontendURL = strings.TrimSpace(url)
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
		r.Get("/meta/rules", s.ruleSchema)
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
		r.Get("/mail/accounts", s.listMailAccounts)
		r.Post("/mail/accounts", s.createMailAccount)
		r.Put("/mail/accounts/{id}", s.updateMailAccount)
		r.Delete("/mail/accounts/{id}", s.deleteMailAccount)
		r.Post("/mail/accounts/{id}/sync", s.syncMailAccount)
		r.Get("/mail/oauth/callback", s.mailOAuthCallback)
		r.Post("/mail/oauth/{provider}/start", s.startMailOAuth)
		r.Post("/mail/oauth/config", s.saveMailOAuthConfig)
		r.Get("/mail/oauth/providers", s.mailOAuthProviders)
		r.Post("/mail/accounts/{id}/oauth/disconnect", s.disconnectMailOAuth)
		r.Get("/mail/messages", s.listMailMessages)
		r.Get("/mail/messages/{id}", s.getMailMessage)
		r.Post("/mail/attachments/{id}/preview", s.previewMailAttachment)
		r.Post("/mail/attachments/{id}/import", s.importMailAttachment)
		r.Post("/imports/preview", s.previewImport)
		r.Post("/imports", s.createImport)
		r.Get("/imports", s.listImports)
		r.Get("/imports/{id}", s.getImport)
		r.Post("/imports/{id}/rollback", s.rollbackImport)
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
		r.Get("/transaction-links/{id}", s.getTransactionLink)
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
		"account_types":     []domain.AccountType{domain.AccountAsset, domain.AccountCash, domain.AccountExpense, domain.AccountRevenue, domain.AccountLiability, domain.AccountDebt, domain.AccountLoan, domain.AccountMortgage, domain.AccountCreditCard},
		"transaction_types": []domain.TransactionType{domain.TxWithdrawal, domain.TxDeposit, domain.TxTransfer, domain.TxOpening, domain.TxReconciliation},
	})
}

func (s *Server) ruleSchema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, rules.Metadata())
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
