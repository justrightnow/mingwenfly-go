package docs

import (
	"encoding/json"
	"net/http"
)

// Handler serves a machine-readable OpenAPI 3 document for the current API.
func Handler() http.Handler {
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       "mingwenfly-go API",
			"version":     "0.2.0",
			"description": "Bootstrap email:password bearer tokens and WEBHOOK_URL are deprecated and will be removed in v1.0; see docs/deprecations.md.",
		},
		"servers": []any{map[string]any{"url": "/"}},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{"type": "http", "scheme": "bearer"},
			},
		},
		"security": []any{map[string]any{"bearerAuth": []string{}}},
		"paths": map[string]any{
			"/api/v1/auth/register": map[string]any{
				"post": operation("Register", "Create the first administrator account", "object"),
			},
			"/api/v1/auth/login": map[string]any{
				"post": operation("Login", "Exchange email and password for a bearer token", "object"),
			},
			"/api/v1/auth/tokens": map[string]any{
				"post": operation("CreateToken", "Create a named API token", "object"),
			},
			"/api/v1/meta/rules": map[string]any{
				"get": operation("GetRuleSchema", "List canonical rule trigger fields, operators and action fields", "object"),
			},
			"/api/v1/accounts": map[string]any{
				"get":  operation("ListAccounts", "List ledger accounts", "array"),
				"post": operation("CreateAccount", "Create a ledger account", "object"),
			},
			"/api/v1/accounts/{id}/balance": map[string]any{
				"post": operation("AdjustBalance", "Apply a signed balance adjustment", "object"),
			},
			"/api/v1/onchain/wallet": map[string]any{
				"get": operation("GetOnchainWallet", "Read Ethereum native balance and recent native ETH transfers from JSON-RPC (read-only, optional address)", "object"),
			},
			"/api/v1/hyperliquid/wallet": map[string]any{
				"get": operation("GetHyperliquidWallet", "Read Hyperliquid account state, fills, funding and ledger activity with per-coin statistics (read-only, optional address)", "object"),
			},
			"/api/v1/transactions": map[string]any{
				"get":  operation("ListTransactions", "List journal lines (filters, search, sort, limit, offset; X-Total-Count)", "array"),
				"post": operation("CreateTransaction", "Create a balanced transaction", "array"),
			},
			"/api/v1/transactions/import": map[string]any{
				"post": map[string]any{
					"summary":     "ImportTransactionsCSV",
					"description": "Legacy adapter for the import workbench: imports CSV rows with flexible headers, resolves accounts/categories/tags by id or name, skips duplicates unless allow_duplicates=true, returns import summary",
					"responses":   map[string]any{"201": map[string]any{"description": "Created"}},
				},
			},
			"/api/v1/transactions/export": map[string]any{
				"get": map[string]any{
					"summary":     "ExportTransactionsCSV",
					"description": "Export one row per transaction group; supports transaction filters (account_id, type, category_id, tag_id, budget_id, date_from, date_to)",
					"responses":   map[string]any{"200": map[string]any{"description": "CSV document"}},
				},
			},
			"/api/v1/rules": map[string]any{
				"get":  operation("ListRules", "List transaction rules", "array"),
				"post": operation("CreateRule", "Create a transaction rule (prefer triggers/actions; legacy single-trigger fields are deprecated)", "object"),
			},
			"/api/v1/rules/run": map[string]any{
				"post": operation("RunRules", "Apply rules to existing transactions (supports dry_run)", "object"),
			},
			"/api/v1/rules/test": map[string]any{
				"post": operation("TestRule", "Preview a rule against one transaction", "object"),
			},
			"/api/v1/transactions/{id}/reconcile": map[string]any{
				"post": operation("ReconcileTransaction", "Set reconciled/cleared state for a transaction group", "object"),
			},
			"/api/v1/transactions/{id}/links": map[string]any{
				"get": operation("GetTransactionLinks", "List links involving a transaction", "array"),
			},
			"/api/v1/transaction-links": map[string]any{
				"get":  operation("ListTransactionLinks", "List transaction links", "array"),
				"post": operation("CreateTransactionLink", "Link two transactions", "object"),
			},
			"/api/v1/transaction-links/{id}": map[string]any{
				"get":    operation("GetTransactionLink", "Get a transaction link", "object"),
				"delete": operation("DeleteTransactionLink", "Delete a transaction link", "none"),
			},
			"/api/v1/recurrences": map[string]any{
				"get":  operation("ListRecurrences", "List recurring templates", "array"),
				"post": operation("CreateRecurrence", "Create a recurring template", "object"),
			},
			"/api/v1/recurrences/run-due": map[string]any{
				"post": operation("RunDueRecurrences", "Execute all recurrences due on or before as_of", "object"),
			},
			"/api/v1/recurrences/{id}": map[string]any{
				"get":    operation("GetRecurrence", "Get a recurring template", "object"),
				"put":    operation("UpdateRecurrence", "Update a recurring template", "object"),
				"delete": operation("DeleteRecurrence", "Delete a recurring template", "none"),
			},
			"/api/v1/recurrences/{id}/run": map[string]any{
				"post": operation("RunRecurrence", "Execute the next occurrence of a recurrence", "object"),
			},
			"/api/v1/auth/me": map[string]any{
				"get": operation("Me", "Get the authenticated user's profile", "object"),
			},
			"/api/v1/users": map[string]any{
				"get":  operation("ListUsers", "List users (admin only)", "array"),
				"post": operation("CreateUser", "Create a user (admin only)", "object"),
			},
			"/api/v1/users/{id}": map[string]any{
				"put":    operation("UpdateUser", "Update a user's role (admin only)", "object"),
				"delete": operation("DeleteUser", "Delete a user (admin only; delete_data=true removes their data)", "none"),
			},
			"/api/v1/webhooks": map[string]any{
				"get":  operation("ListWebhooks", "List webhooks", "array"),
				"post": operation("CreateWebhook", "Create a webhook subscription", "object"),
			},
			"/api/v1/webhook-events": map[string]any{
				"get": operation("ListWebhookEvents", "List supported webhook event names", "array"),
			},
			"/api/v1/webhooks/{id}": map[string]any{
				"get":    operation("GetWebhook", "Get a webhook", "object"),
				"put":    operation("UpdateWebhook", "Update a webhook", "object"),
				"delete": operation("DeleteWebhook", "Delete a webhook and its deliveries", "none"),
			},
			"/api/v1/webhooks/{id}/test": map[string]any{
				"post": operation("TestWebhook", "Send a test delivery to a webhook", "object"),
			},
			"/api/v1/webhooks/{id}/deliveries": map[string]any{
				"get": operation("ListWebhookDeliveries", "List delivery attempts for a webhook", "array"),
			},
			"/api/v1/webhooks/{id}/deliveries/{deliveryID}/redeliver": map[string]any{
				"post": operation("RedeliverWebhook", "Resend a stored webhook delivery", "object"),
			},
			"/api/v1/notifications": map[string]any{
				"get": operation("ListNotifications", "List in-app notifications (unread=true, limit)", "array"),
			},
			"/api/v1/notifications/{id}": map[string]any{
				"delete": operation("DeleteNotification", "Delete a notification", "none"),
			},
			"/api/v1/notifications/{id}/read": map[string]any{
				"post": operation("ReadNotification", "Mark a notification as read", "none"),
			},
			"/api/v1/notifications/read-all": map[string]any{
				"post": operation("ReadAllNotifications", "Mark all notifications as read", "none"),
			},
			"/api/v1/available-budgets": map[string]any{
				"get": operation("AvailableBudgets", "Get total available budget and spending (optional currency, date_from, date_to)", "object"),
			},
			"/api/v1/reports/summary": map[string]any{
				"get": operation("Summary", "Get totals and net worth (optional date_from, date_to, currency)", "object"),
			},
			"/api/v1/reports/categories": map[string]any{
				"get": operation("CategoryReport", "Get income and expense by category (optional date range)", "object"),
			},
			"/api/v1/reports/monthly": map[string]any{
				"get": operation("MonthlyReport", "Get income and expense by month (optional date range)", "object"),
			},
			"/api/v1/reports/budgets": map[string]any{
				"get": operation("BudgetReport", "Get budget limits with spent and remaining amounts", "object"),
			},
			"/api/v1/reports/accounts": map[string]any{
				"get": operation("AccountReport", "Get inflow, outflow and net change per account (optional date range)", "object"),
			},
			"/api/v1/reports/tags": map[string]any{
				"get": operation("TagReport", "Get income and expense by tag (optional date range)", "object"),
			},
			"/api/v1/reports/net-worth": map[string]any{
				"get": operation("NetWorthReport", "Get net worth trend points (date range, interval=month|day)", "object"),
			},
			"/api/v1/budgets": map[string]any{
				"get":  operation("ListBudgets", "List budgets with usage", "array"),
				"post": operation("CreateBudget", "Create a budget limit", "object"),
			},
			"/api/v1/ledger/repair": map[string]any{
				"post": operation("LedgerRepair", "Recompute account balances from the ledger", "object"),
			},
			"/api/v1/ledger/check": map[string]any{
				"get": operation("LedgerCheck", "Check double-entry consistency and account balances", "object"),
			},
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec)
	})
}

func operation(summary, description, responseType string) map[string]any {
	return map[string]any{
		"summary":     summary,
		"description": description,
		"responses": map[string]any{
			"200": map[string]any{
				"description": "Success",
				"content": map[string]any{
					"application/json": map[string]any{"schema": map[string]any{"type": responseType}},
				},
			},
		},
	}
}
