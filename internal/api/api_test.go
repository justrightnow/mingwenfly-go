package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

func TestHealthz(t *testing.T) {
	st, err := store.Open(context.Background(), "sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	New(st).Router().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ok") {
		t.Fatalf("bad response: %d %s", w.Code, w.Body.String())
	}
}

func newTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), "sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return New(st), st
}

func request(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func createTestAccount(t *testing.T, st *store.Store, name string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{Name: name, Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func decodeAccounts(t *testing.T, w *httptest.ResponseRecorder) []domain.Account {
	t.Helper()
	var out []domain.Account
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCreateTransactionUpdatesBalancesOnce(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "groceries")
	body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"12.50","currency":"CNY","description":"lunch"}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	if w.Code != 201 {
		t.Fatalf("create transaction: %d %s", w.Code, w.Body.String())
	}
	accounts, err := st.ListAccounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		switch a.ID {
		case src.ID:
			if a.Balance != "-12.50" {
				t.Fatalf("source balance = %s, want -12.50", a.Balance)
			}
		case target.ID:
			if a.Balance != "12.50" {
				t.Fatalf("target balance = %s, want 12.50", a.Balance)
			}
		}
	}
}

func TestCSVImportBalancesOnceAndAppliesRule(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "market")
	rule := domain.Rule{Name: "market category", Field: "description", Operator: "contains", Value: "vegetables", ActionField: "category_id", ActionValue: "cat-vegetables", Enabled: true}
	if _, err := st.CreateRule(context.Background(), rule); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"date", "type", "source_id", "target_id", "amount", "currency", "description", "category_id"})
	_ = cw.Write([]string{"2026-01-02", "withdrawal", src.ID, target.ID, "8.80", "CNY", "vegetables", ""})
	cw.Flush()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/import", &buf)
	w := httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("import: %d %s", w.Code, w.Body.String())
	}
	txs, err := st.ListTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("journal lines = %d, want 2", len(txs))
	}
	for _, tx := range txs {
		if tx.CategoryID != "cat-vegetables" {
			t.Fatalf("rule not applied: category = %q", tx.CategoryID)
		}
	}
	accounts, err := st.ListAccounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		if a.ID == src.ID && a.Balance != "-8.80" {
			t.Fatalf("source balance = %s, want -8.80", a.Balance)
		}
		if a.ID == target.ID && a.Balance != "8.80" {
			t.Fatalf("target balance = %s, want 8.80", a.Balance)
		}
	}
}

func TestRecurrenceRun(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "bank")
	target := createTestAccount(t, st, "rent")
	r := domain.Recurrence{Name: "rent", Type: domain.TxWithdrawal, SourceID: src.ID, TargetID: target.ID, Amount: "100.00", Currency: "CNY", StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), NextDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), IntervalDays: 30, Active: true}
	if _, err := st.CreateRecurrence(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListRecurrences(context.Background())
	if err != nil || len(items) != 1 {
		t.Fatalf("list recurrences: %v %v", items, err)
	}
	w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences/"+items[0].ID+"/run", "")
	if w.Code != 200 {
		t.Fatalf("run recurrence: %d %s", w.Code, w.Body.String())
	}
	items, err = st.ListRecurrences(context.Background())
	if err != nil || len(items) != 1 {
		t.Fatalf("list recurrences after run: %v %v", items, err)
	}
	want := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	if !items[0].NextDate.Equal(want) {
		t.Fatalf("next date = %s, want %s", items[0].NextDate, want)
	}
}

func TestRegisterLoginAndBearerAuth(t *testing.T) {
	s, st := newTestServer(t)
	st.RequireAuth(true)
	h := s.Router()
	unauth := request(t, h, http.MethodGet, "/api/v1/accounts", "")
	if unauth.Code != 401 {
		t.Fatalf("unauthorized request: %d %s", unauth.Code, unauth.Body.String())
	}
	reg := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"owner@example.com","password":"password123"}`)
	if reg.Code != 201 {
		t.Fatalf("register: %d %s", reg.Code, reg.Body.String())
	}
	login := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"owner@example.com","password":"password123"}`)
	if login.Code != 200 {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &result); err != nil || result.Token == "" {
		t.Fatalf("login response: %s %v", login.Body.String(), err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+result.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("authenticated request: %d %s", w.Code, w.Body.String())
	}
}

func TestReportsCountGroupsOnce(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "salary")
	target := createTestAccount(t, st, "wallet")
	cat, err := st.CreateCategory(context.Background(), domain.Category{Name: "groceries"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"type":"deposit","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"100.00","currency":"CNY","date":"2026-02-03T00:00:00Z","category_id":"` + cat.ID + `"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
		t.Fatalf("create deposit: %d %s", w.Code, w.Body.String())
	}
	body = `{"type":"withdrawal","source_id":"` + target.ID + `","target_id":"` + src.ID + `","amount":"20.00","currency":"CNY","date":"2026-02-04T00:00:00Z","category_id":"` + cat.ID + `"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
		t.Fatalf("create withdrawal: %d %s", w.Code, w.Body.String())
	}
	summary := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary", "")
	if summary.Code != 200 {
		t.Fatalf("summary: %d %s", summary.Code, summary.Body.String())
	}
	var result struct {
		TransactionCount int    `json:"transaction_count"`
		JournalLines     int    `json:"journal_lines"`
		Income           string `json:"income"`
		Expense          string `json:"expense"`
		NetWorth         string `json:"net_worth"`
	}
	if err := json.Unmarshal(summary.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.TransactionCount != 2 || result.JournalLines != 4 || result.Income != "100.00" || result.Expense != "20.00" {
		t.Fatalf("unexpected summary: %+v", result)
	}
	if result.NetWorth != "0.00" {
		t.Fatalf("net worth = %s, want 0.00", result.NetWorth)
	}
	categories := request(t, s.Router(), http.MethodGet, "/api/v1/reports/categories", "")
	if !strings.Contains(categories.Body.String(), `"20.00"`) {
		t.Fatalf("category report: %s", categories.Body.String())
	}
	monthly := request(t, s.Router(), http.MethodGet, "/api/v1/reports/monthly", "")
	if !strings.Contains(monthly.Body.String(), `"2026-02"`) {
		t.Fatalf("monthly report: %s", monthly.Body.String())
	}
}

func TestDeleteTransactionReversesBalance(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "market")
	body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"15.00","currency":"CNY"}`
	created := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	var lines []domain.Transaction
	if err := json.Unmarshal(created.Body.Bytes(), &lines); err != nil || len(lines) != 2 {
		t.Fatalf("create response: %s %v", created.Body.String(), err)
	}
	deleted := request(t, s.Router(), http.MethodDelete, "/api/v1/transactions/"+lines[0].ID, "")
	if deleted.Code != 204 {
		t.Fatalf("delete: %d %s", deleted.Code, deleted.Body.String())
	}
	for _, id := range []string{src.ID, target.ID} {
		a, err := st.GetAccount(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if a.Balance != "0.00" {
			t.Fatalf("balance after delete = %s, want 0.00", a.Balance)
		}
	}
}

func TestSummaryEndpointReportsNetWorth(t *testing.T) {
	s, st := newTestServer(t)
	createTestAccount(t, st, "cash")
	w := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"net_worth":"0.00"`) {
		t.Fatalf("summary: %d %s", w.Code, w.Body.String())
	}
}

func TestTransactionMetadataPersistence(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "bank")
	target := createTestAccount(t, st, "market")
	body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"3.21","currency":"CNY","description":"shop","external_id":"pocketmoney-42","notes":"pocket money","piggy_bank_id":"pb-1","cleared":true}`
	created := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	if created.Code != 201 {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var lines []domain.Transaction
	if err := json.Unmarshal(created.Body.Bytes(), &lines); err != nil || len(lines) != 2 {
		t.Fatalf("decode: %s %v", created.Body.String(), err)
	}
	got := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+lines[0].ID, "")
	if got.Code != 200 {
		t.Fatalf("get: %d %s", got.Code, got.Body.String())
	}
	var tx domain.Transaction
	if err := json.Unmarshal(got.Body.Bytes(), &tx); err != nil {
		t.Fatal(err)
	}
	if tx.ExternalID != "pocketmoney-42" || tx.Notes != "pocket money" || tx.PiggyBankID != "pb-1" || !tx.Cleared {
		t.Fatalf("metadata not persisted: %+v", tx)
	}
}

func TestPiggyBankAndAuditLog(t *testing.T) {
	s, st := newTestServer(t)
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/accounts", `{"name":"audit wallet","type":"asset","currency":"CNY"}`); w.Code != 201 {
		t.Fatalf("create audited account: %d %s", w.Code, w.Body.String())
	}
	account := createTestAccount(t, st, "savings")
	created := request(t, s.Router(), http.MethodPost, "/api/v1/piggy-banks", `{"name":"new laptop","account_id":"`+account.ID+`","currency":"CNY","target_amount":"5000.00"}`)
	if created.Code != 201 {
		t.Fatalf("create piggy bank: %d %s", created.Code, created.Body.String())
	}
	var bank domain.PiggyBank
	if err := json.Unmarshal(created.Body.Bytes(), &bank); err != nil {
		t.Fatal(err)
	}
	deposited := request(t, s.Router(), http.MethodPost, "/api/v1/piggy-banks/"+bank.ID+"/deposit", `{"amount":"120.50"}`)
	if deposited.Code != 200 || !strings.Contains(deposited.Body.String(), `"current_amount":"120.50"`) {
		t.Fatalf("deposit: %d %s", deposited.Code, deposited.Body.String())
	}
	accountAfterDeposit, err := st.GetAccount(context.Background(), account.ID)
	if err != nil || accountAfterDeposit.Balance != "-120.50" {
		t.Fatalf("account balance after piggy deposit = %v %v", accountAfterDeposit, err)
	}
	withdrawn := request(t, s.Router(), http.MethodPost, "/api/v1/piggy-banks/"+bank.ID+"/withdraw", `{"amount":"20.50"}`)
	accountAfterWithdraw, err := st.GetAccount(context.Background(), account.ID)
	if err != nil || accountAfterWithdraw.Balance != "-100.00" {
		t.Fatalf("account balance after piggy withdraw = %v %v", accountAfterWithdraw, err)
	}
	if withdrawn.Code != 200 || !strings.Contains(withdrawn.Body.String(), `"current_amount":"100.00"`) {
		t.Fatalf("withdraw: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	src := createTestAccount(t, st, "wallet")
	txBody := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + account.ID + `","amount":"9.00","currency":"CNY","description":"coffee"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", txBody); w.Code != 201 {
		t.Fatalf("create transaction: %d %s", w.Code, w.Body.String())
	}
	audit := request(t, s.Router(), http.MethodGet, "/api/v1/audit-log", "")
	if audit.Code != 200 {
		t.Fatalf("audit log: %d %s", audit.Code, audit.Body.String())
	}
	for _, action := range []string{"account.created", "piggy_bank.created", "piggy_bank.deposited", "transaction.created"} {
		if !strings.Contains(audit.Body.String(), action) {
			t.Fatalf("audit log missing %s: %s", action, audit.Body.String())
		}
	}
}

func TestRuleNewFieldsTakePrecedence(t *testing.T) {
	s, st := newTestServer(t)
	cat, err := st.CreateCategory(context.Background(), domain.Category{Name: "new-field-cat"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"name":"precedence","field":"description","operator":"contains","value":"legacy","action_field":"description","action_value":"legacy-out","triggers":[{"field":"description","operator":"contains","value":"new"},{"field":"amount","operator":"greater_than","value":"5"}],"actions":[{"field":"category_id","value":"` + cat.ID + `"}]}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/rules", body)
	if w.Code != 201 {
		t.Fatalf("create rule: %d %s", w.Code, w.Body.String())
	}
	var created domain.Rule
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Triggers) != 2 || created.Triggers[0].Value != "new" || created.Value != "new" {
		t.Fatalf("new triggers should win over legacy fields: %+v", created)
	}
	if len(created.Actions) != 1 || created.Actions[0].Field != "category_id" || created.ActionField != "category_id" {
		t.Fatalf("new actions should win over legacy fields: %+v", created)
	}
}

func TestCRUDEndpointsAndTransactionFilters(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()

	account, err := st.CreateAccount(context.Background(), domain.Account{Name: "checking", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	expense, err := st.CreateAccount(context.Background(), domain.Account{Name: "expenses", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	updated := request(t, h, http.MethodPut, "/api/v1/accounts/"+account.ID, `{"name":"checking-2","type":"asset","currency":"CNY","initial_balance":"0","include_net_worth":true,"active":true}`)
	if updated.Code != 200 || !strings.Contains(updated.Body.String(), "checking-2") {
		t.Fatalf("update account: %d %s", updated.Code, updated.Body.String())
	}

	catCreated := request(t, h, http.MethodPost, "/api/v1/categories", `{"name":"food"}`)
	var cat domain.Category
	if err := json.Unmarshal(catCreated.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if w := request(t, h, http.MethodPut, "/api/v1/categories/"+cat.ID, `{"name":"groceries"}`); w.Code != 200 {
		t.Fatalf("update category: %d %s", w.Code, w.Body.String())
	}

	tagCreated := request(t, h, http.MethodPost, "/api/v1/tags", `{"name":"weekend"}`)
	var tag domain.Tag
	if err := json.Unmarshal(tagCreated.Body.Bytes(), &tag); err != nil {
		t.Fatal(err)
	}
	if w := request(t, h, http.MethodPut, "/api/v1/tags/"+tag.ID, `{"name":"market"}`); w.Code != 200 {
		t.Fatalf("update tag: %d %s", w.Code, w.Body.String())
	}

	txBody := `{"type":"withdrawal","source_id":"` + account.ID + `","target_id":"` + expense.ID + `","amount":"4.00","currency":"CNY","date":"2026-03-05T00:00:00Z","category_id":"` + cat.ID + `","tag_ids":["` + tag.ID + `"]}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", txBody); w.Code != 201 {
		t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
	}
	filtered := request(t, h, http.MethodGet, "/api/v1/transactions?account_id="+account.ID+"&type=withdrawal&category_id="+cat.ID+"&tag_id="+tag.ID+"&date_from=2026-03-01&date_to=2026-03-31&limit=1", "")
	var lines []domain.Transaction
	if err := json.Unmarshal(filtered.Body.Bytes(), &lines); err != nil || len(lines) != 1 {
		t.Fatalf("filter transactions: %d %s %v", filtered.Code, filtered.Body.String(), err)
	}
	noMatch := request(t, h, http.MethodGet, "/api/v1/transactions?date_from=2026-04-01", "")
	if !strings.Contains(noMatch.Body.String(), "[]") {
		t.Fatalf("unexpected date filter result: %s", noMatch.Body.String())
	}

	ruleCreated := request(t, h, http.MethodPost, "/api/v1/rules", `{"name":"rule","field":"description","operator":"contains","value":"tea","action_field":"description","action_value":"coffee"}`)
	var rule domain.Rule
	if err := json.Unmarshal(ruleCreated.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if w := request(t, h, http.MethodPut, "/api/v1/rules/"+rule.ID, `{"name":"rule2","field":"description","operator":"equals","value":"tea","action_field":"description","action_value":"coffee"}`); w.Code != 200 {
		t.Fatalf("update rule: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/rules/"+rule.ID, ""); w.Code != 204 {
		t.Fatalf("delete rule: %d %s", w.Code, w.Body.String())
	}

	budgetCreated := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"monthly","amount":"100.00","currency":"CNY"}`)
	var budget domain.BudgetLimit
	if err := json.Unmarshal(budgetCreated.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	if w := request(t, h, http.MethodPut, "/api/v1/budgets/"+budget.ID, `{"name":"monthly2","amount":"120.00","currency":"CNY"}`); w.Code != 200 {
		t.Fatalf("update budget: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/budgets/"+budget.ID, ""); w.Code != 204 {
		t.Fatalf("delete budget: %d %s", w.Code, w.Body.String())
	}

	if w := request(t, h, http.MethodDelete, "/api/v1/tags/"+tag.ID, ""); w.Code != 204 {
		t.Fatalf("delete tag: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/categories/"+cat.ID, ""); w.Code != 204 {
		t.Fatalf("delete category: %d %s", w.Code, w.Body.String())
	}
}

func TestExchangeRateAndSummaryConversion(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "market")
	body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"10.00","currency":"CNY"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
		t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
	}
	rateCreated := request(t, s.Router(), http.MethodPost, "/api/v1/exchange-rates", `{"source":"CNY","target":"USD","rate":"0.1400","provider":"manual"}`)
	if rateCreated.Code != 201 {
		t.Fatalf("create rate: %d %s", rateCreated.Code, rateCreated.Body.String())
	}
	converted := request(t, s.Router(), http.MethodGet, "/api/v1/exchange-rates/convert?amount=25&source=CNY&target=USD", "")
	if converted.Code != 200 || !strings.Contains(converted.Body.String(), `"converted":"3.50"`) {
		t.Fatalf("convert: %d %s", converted.Code, converted.Body.String())
	}
	summary := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary?currency=USD", "")
	if summary.Code != 200 || !strings.Contains(summary.Body.String(), `"expense":"1.40"`) {
		t.Fatalf("converted summary: %d %s", summary.Code, summary.Body.String())
	}
}

func TestAttachmentUploadListDownloadDelete(t *testing.T) {
	s, _ := newTestServer(t)
	s.WithUploadDir(t.TempDir())
	h := s.Router()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", "receipt.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("receipt"))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments?object_type=transaction&object_id=tx-1", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	created := httptest.NewRecorder()
	h.ServeHTTP(created, req)
	if created.Code != 201 {
		t.Fatalf("upload: %d %s", created.Code, created.Body.String())
	}
	var a domain.Attachment
	if err := json.Unmarshal(created.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	listed := request(t, h, http.MethodGet, "/api/v1/attachments?object_type=transaction&object_id=tx-1", "")
	if listed.Code != 200 || !strings.Contains(listed.Body.String(), "receipt.txt") {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	downloaded := request(t, h, http.MethodGet, "/api/v1/attachments/"+a.ID+"/download", "")
	if downloaded.Code != 200 || downloaded.Body.String() != "receipt" {
		t.Fatalf("download: %d %s", downloaded.Code, downloaded.Body.String())
	}
	deleted := request(t, h, http.MethodDelete, "/api/v1/attachments/"+a.ID, "")
	if deleted.Code != 204 {
		t.Fatalf("delete: %d %s", deleted.Code, deleted.Body.String())
	}
}

func TestTokenListRevokeAndTOTPSetup(t *testing.T) {
	s, st := newTestServer(t)
	st.RequireAuth(true)
	h := s.Router()
	if w := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"admin@example.com","password":"password123"}`); w.Code != 201 {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	login := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"admin@example.com","password":"password123"}`)
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &result); err != nil || result.Token == "" {
		t.Fatalf("login: %s %v", login.Body.String(), err)
	}
	authed := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+result.Token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	tokens := authed(http.MethodGet, "/api/v1/auth/tokens", "")
	if tokens.Code != 200 || !strings.Contains(tokens.Body.String(), "login") {
		t.Fatalf("list tokens: %d %s", tokens.Code, tokens.Body.String())
	}
	created := authed(http.MethodPost, "/api/v1/auth/tokens", `{"name":"integration"}`)
	var createdToken struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdToken); err != nil || createdToken.Token == "" {
		t.Fatalf("create token: %s %v", created.Body.String(), err)
	}
	tokens = authed(http.MethodGet, "/api/v1/auth/tokens", "")
	var list []domain.APIToken
	if err := json.Unmarshal(tokens.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("token list: %s %v", tokens.Body.String(), err)
	}
	revokedID := ""
	for _, token := range list {
		if token.Name == "integration" {
			revokedID = token.ID
		}
	}
	if revokedID == "" {
		t.Fatal("integration token missing")
	}
	if w := authed(http.MethodDelete, "/api/v1/auth/tokens/"+revokedID, ""); w.Code != 204 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+createdToken.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("revoked token still works: %d %s", w.Code, w.Body.String())
	}
	setup := authed(http.MethodPost, "/api/v1/auth/totp/setup", "")
	var totp struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(setup.Body.Bytes(), &totp); err != nil || len(totp.Secret) != 32 {
		t.Fatalf("totp setup: %s %v", setup.Body.String(), err)
	}
}

func TestSoftDeleteRestoreAndRuleGroups(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "market")
	body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"2.00","currency":"CNY"}`
	created := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	var lines []domain.Transaction
	if err := json.Unmarshal(created.Body.Bytes(), &lines); err != nil || len(lines) != 2 {
		t.Fatalf("create: %s %v", created.Body.String(), err)
	}
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/transactions/"+lines[0].ID, ""); w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	deleted := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/deleted", "")
	if !strings.Contains(deleted.Body.String(), lines[0].ID) {
		t.Fatalf("deleted list: %s", deleted.Body.String())
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+lines[0].ID+"/restore", ""); w.Code != 204 {
		t.Fatalf("restore: %d %s", w.Code, w.Body.String())
	}
	group := request(t, s.Router(), http.MethodPost, "/api/v1/rule-groups", `{"name":"groceries","description":"market rules"}`)
	if group.Code != 201 {
		t.Fatalf("rule group: %d %s", group.Code, group.Body.String())
	}
	groups := request(t, s.Router(), http.MethodGet, "/api/v1/rule-groups", "")
	if !strings.Contains(groups.Body.String(), "groceries") {
		t.Fatalf("rule groups: %s", groups.Body.String())
	}
}

func TestTransferEndpoint(t *testing.T) {
	s, st := newTestServer(t)
	from := createTestAccount(t, st, "checking")
	to := createTestAccount(t, st, "savings")
	if err := st.UpdateBalance(context.Background(), from.ID, decimal.NewFromInt(200)); err != nil {
		t.Fatal(err)
	}
	w := request(t, s.Router(), http.MethodPost, "/api/v1/transfers", `{"from_id":"`+from.ID+`","to_id":"`+to.ID+`","amount":"25.00","currency":"CNY"}`)
	if w.Code != 201 {
		t.Fatalf("transfer: %d %s", w.Code, w.Body.String())
	}
	fromAfter, _ := st.GetAccount(context.Background(), from.ID)
	toAfter, _ := st.GetAccount(context.Background(), to.ID)
	if fromAfter.Balance != "175.00" || toAfter.Balance != "25.00" {
		t.Fatalf("balances = %s / %s", fromAfter.Balance, toAfter.Balance)
	}
	overdraft := request(t, s.Router(), http.MethodPost, "/api/v1/transfers", `{"from_id":"`+from.ID+`","to_id":"`+to.ID+`","amount":"300.00","currency":"CNY"}`)
	if overdraft.Code != 400 || !strings.Contains(overdraft.Body.String(), "insufficient funds") {
		t.Fatalf("overdraft: %d %s", overdraft.Code, overdraft.Body.String())
	}
}

func TestLedgerCheckAndReconciliation(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")

	body := `{"type":"reconciliation","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"25.00","currency":"CNY"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
		t.Fatalf("reconciliation create: %d %s", w.Code, w.Body.String())
	}
	check := request(t, s.Router(), http.MethodGet, "/api/v1/ledger/check", "")
	if check.Code != 200 || !strings.Contains(check.Body.String(), `"ok":true`) {
		t.Fatalf("ledger check: %d %s", check.Code, check.Body.String())
	}

	negative := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"-1.00","currency":"CNY"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", negative); w.Code != 400 {
		t.Fatalf("negative amount: %d %s", w.Code, w.Body.String())
	}
	self := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + src.ID + `","amount":"1.00","currency":"CNY"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", self); w.Code != 400 {
		t.Fatalf("self transfer: %d %s", w.Code, w.Body.String())
	}

	// Corrupt the stored balance to ensure the check reports it.
	if err := st.UpdateBalance(context.Background(), src.ID, decimal.RequireFromString("10.00")); err != nil {
		t.Fatal(err)
	}
	broken := request(t, s.Router(), http.MethodGet, "/api/v1/ledger/check", "")
	if broken.Code != 200 || !strings.Contains(broken.Body.String(), `"ok":false`) || !strings.Contains(broken.Body.String(), "balance_mismatch") {
		t.Fatalf("expected balance mismatch: %d %s", broken.Code, broken.Body.String())
	}
}

func TestBudgetUsageReportAndValidation(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")

	created := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"groceries","amount":"100.00","currency":"CNY","start_date":"2026-03-01T00:00:00Z","end_date":"2026-03-31T23:59:59Z"}`)
	if created.Code != 201 {
		t.Fatalf("create budget: %d %s", created.Code, created.Body.String())
	}
	var budget domain.BudgetLimit
	if err := json.Unmarshal(created.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	if !budget.Active {
		t.Fatalf("budget should default to active: %+v", budget)
	}

	tx := func(typ, amount, date string) {
		body := `{"type":"` + typ + `","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"` + amount + `","currency":"CNY","date":"` + date + `","budget_id":"` + budget.ID + `"}`
		if w := request(t, h, http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
			t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
		}
	}
	tx("withdrawal", "60.00", "2026-03-05T00:00:00Z")
	tx("withdrawal", "50.00", "2026-03-10T00:00:00Z")
	tx("withdrawal", "99.00", "2026-02-28T00:00:00Z")
	tx("deposit", "40.00", "2026-03-06T00:00:00Z")

	got := request(t, h, http.MethodGet, "/api/v1/budgets/"+budget.ID, "")
	if got.Code != 200 || !strings.Contains(got.Body.String(), `"spent":"110.00"`) || !strings.Contains(got.Body.String(), `"remaining":"-10.00"`) || !strings.Contains(got.Body.String(), `"over_budget":true`) {
		t.Fatalf("budget usage: %d %s", got.Code, got.Body.String())
	}
	list := request(t, h, http.MethodGet, "/api/v1/budgets", "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"transaction_count":2`) {
		t.Fatalf("budget list: %d %s", list.Code, list.Body.String())
	}
	report := request(t, h, http.MethodGet, "/api/v1/reports/budgets?date_from=2026-03-01&date_to=2026-03-05", "")
	if report.Code != 200 || !strings.Contains(report.Body.String(), `"spent":"60.00"`) {
		t.Fatalf("budget report: %d %s", report.Code, report.Body.String())
	}
	filtered := request(t, h, http.MethodGet, "/api/v1/transactions?budget_id="+budget.ID, "")
	if filtered.Code != 200 || !strings.Contains(filtered.Body.String(), `"budget_id":"`+budget.ID+`"`) {
		t.Fatalf("budget filter: %d %s", filtered.Code, filtered.Body.String())
	}
	bad := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"bad","amount":"-1","currency":"CNY"}`)
	if bad.Code != 400 {
		t.Fatalf("negative budget amount: %d %s", bad.Code, bad.Body.String())
	}
	badDates := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"bad","amount":"10","currency":"CNY","start_date":"2026-04-01T00:00:00Z","end_date":"2026-03-01T00:00:00Z"}`)
	if badDates.Code != 400 {
		t.Fatalf("inverted dates: %d %s", badDates.Code, badDates.Body.String())
	}
	// Partial update keeps active flag and dates.
	off := request(t, h, http.MethodPut, "/api/v1/budgets/"+budget.ID, `{"active":false}`)
	if off.Code != 200 || !strings.Contains(off.Body.String(), `"active":false`) || !strings.Contains(off.Body.String(), `"amount":"100.00"`) {
		t.Fatalf("partial budget update: %d %s", off.Code, off.Body.String())
	}
}

func TestRuleEngineTriggersGroupsAndRun(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	src := createTestAccount(t, st, "wallet")
	expense := createTestAccount(t, st, "shop")
	cat := request(t, h, http.MethodPost, "/api/v1/categories", `{"name":"coffee"}`)
	var category domain.Category
	if err := json.Unmarshal(cat.Body.Bytes(), &category); err != nil {
		t.Fatal(err)
	}
	group := request(t, h, http.MethodPost, "/api/v1/rule-groups", `{"name":"daily"}`)
	var rg domain.RuleGroup
	if err := json.Unmarshal(group.Body.Bytes(), &rg); err != nil {
		t.Fatal(err)
	}

	// Existing transaction created before the rule should be updated by /rules/run.
	pre := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + expense.ID + `","amount":"9.50","currency":"CNY","description":"coffee beans","date":"2026-03-05T00:00:00Z"}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", pre); w.Code != 201 {
		t.Fatalf("pre tx: %d %s", w.Code, w.Body.String())
	}
	ruleBody := `{"name":"coffee","rule_group_id":"` + rg.ID + `","triggers":[{"field":"description","operator":"contains","value":"coffee"},{"field":"amount","operator":"greater_than","value":"5"}],"actions":[{"field":"category_id","value":"` + category.ID + `"},{"field":"add_tag","value":"morning"}]}`
	created := request(t, h, http.MethodPost, "/api/v1/rules", ruleBody)
	if created.Code != 201 || !strings.Contains(created.Body.String(), `"triggers"`) || !strings.Contains(created.Body.String(), `"actions"`) {
		t.Fatalf("create rule: %d %s", created.Code, created.Body.String())
	}
	var rule domain.Rule
	if err := json.Unmarshal(created.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}

	dry := request(t, h, http.MethodPost, "/api/v1/rules/run?dry_run=true", `{"rule_id":"`+rule.ID+`"}`)
	if dry.Code != 200 || !strings.Contains(dry.Body.String(), `"matched_groups":1`) || !strings.Contains(dry.Body.String(), `"updated_groups":0`) {
		t.Fatalf("dry run: %d %s", dry.Code, dry.Body.String())
	}
	run := request(t, h, http.MethodPost, "/api/v1/rules/run", `{"rule_id":"`+rule.ID+`"}`)
	if run.Code != 200 || !strings.Contains(run.Body.String(), `"updated_groups":1`) || !strings.Contains(run.Body.String(), `"updated_lines":2`) {
		t.Fatalf("run rules: %d %s", run.Code, run.Body.String())
	}
	txs, _ := st.ListTransactions(context.Background())
	for _, tx := range txs {
		if tx.CategoryID != category.ID || len(tx.TagIDs) != 1 || tx.TagIDs[0] != "morning" {
			t.Fatalf("rule not persisted: %+v", tx)
		}
	}

	// New transaction matching the rule gets the category automatically.
	post := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + expense.ID + `","amount":"7.00","currency":"CNY","description":"coffee to go"}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", post); w.Code != 201 {
		t.Fatalf("post tx: %d %s", w.Code, w.Body.String())
	}
	txs, _ = st.ListTransactions(context.Background())
	if txs[0].CategoryID != category.ID {
		t.Fatalf("rule not applied on create: %+v", txs[0])
	}

	// Disabling the group skips its rules on new transactions.
	if w := request(t, h, http.MethodPut, "/api/v1/rule-groups/"+rg.ID, `{"name":"daily","active":false}`); w.Code != 200 {
		t.Fatalf("disable group: %d %s", w.Code, w.Body.String())
	}
	post2 := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + expense.ID + `","amount":"8.00","currency":"CNY","description":"coffee again"}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", post2); w.Code != 201 {
		t.Fatalf("post tx 2: %d %s", w.Code, w.Body.String())
	}
	txs, _ = st.ListTransactions(context.Background())
	if txs[0].CategoryID == category.ID {
		t.Fatalf("inactive group rule should not apply: %+v", txs[0])
	}

	test := request(t, h, http.MethodPost, "/api/v1/rules/test", `{"rule":{"name":"t","field":"description","operator":"contains","value":"tea","action_field":"description","action_value":"drink","enabled":true},"transaction":{"id":"x","description":"iced tea"}}`)
	if test.Code != 200 || !strings.Contains(test.Body.String(), `"drink"`) {
		t.Fatalf("test rule: %d %s", test.Code, test.Body.String())
	}
}

func TestRecurrenceSchedulingAndRunDue(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "bank")
	target := createTestAccount(t, st, "rent")

	// Validation errors.
	bad := `{"name":"bad","type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + src.ID + `","amount":"10","currency":"CNY","start_date":"2026-01-01"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences", bad); w.Code != 400 {
		t.Fatalf("self-transfer recurrence should fail: %d %s", w.Code, w.Body.String())
	}
	badRepeat := `{"name":"bad","type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"10","currency":"CNY","start_date":"2026-01-01","repeat_type":"fortnightly"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences", badRepeat); w.Code != 400 {
		t.Fatalf("bad repeat type should fail: %d %s", w.Code, w.Body.String())
	}

	// Monthly recurrence clamped to month end, limited to two repetitions.
	monthly := `{"name":"rent","type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"100.00","currency":"CNY","start_date":"2026-01-31","repeat_type":"monthly","repeat_every":1,"remaining_repetitions":2}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences", monthly)
	if w.Code != 201 {
		t.Fatalf("create monthly recurrence: %d %s", w.Code, w.Body.String())
	}
	var created domain.Recurrence
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.RepeatType != "monthly" || created.RepeatEvery != 1 || created.RemainingRepetitions != 2 {
		t.Fatalf("unexpected recurrence: %+v", created)
	}

	// Daily recurrence bounded by repeat_until.
	daily := `{"name":"coffee","type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"5.00","currency":"CNY","start_date":"2026-04-01","repeat_type":"daily","repeat_until":"2026-04-03"}`
	w = request(t, s.Router(), http.MethodPost, "/api/v1/recurrences", daily)
	if w.Code != 201 {
		t.Fatalf("create daily recurrence: %d %s", w.Code, w.Body.String())
	}

	w = request(t, s.Router(), http.MethodPost, "/api/v1/recurrences/run-due?as_of=2026-04-10", "")
	if w.Code != 200 {
		t.Fatalf("run due: %d %s", w.Code, w.Body.String())
	}
	var due struct {
		AsOf     time.Time `json:"as_of"`
		Executed int       `json:"executed"`
		Results  []struct {
			RecurrenceID string    `json:"recurrence_id"`
			Date         time.Time `json:"date"`
			NextDate     time.Time `json:"next_date"`
			Active       bool      `json:"active"`
		} `json:"results"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &due); err != nil {
		t.Fatal(err)
	}
	if due.Executed != 5 {
		t.Fatalf("executed = %d, want 5: %s", due.Executed, w.Body.String())
	}
	var monthlyDates []time.Time
	for _, res := range due.Results {
		if res.RecurrenceID == created.ID {
			monthlyDates = append(monthlyDates, res.Date)
		}
	}
	want := []time.Time{
		time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}
	if len(monthlyDates) != 2 || !monthlyDates[0].Equal(want[0]) || !monthlyDates[1].Equal(want[1]) {
		t.Fatalf("monthly run dates = %v, want %v", monthlyDates, want)
	}

	// Both recurrences should now be inactive; a second run executes nothing.
	w = request(t, s.Router(), http.MethodPost, "/api/v1/recurrences/run-due?as_of=2026-04-10", "")
	if err := json.Unmarshal(w.Body.Bytes(), &due); err != nil {
		t.Fatal(err)
	}
	if due.Executed != 0 {
		t.Fatalf("second run executed = %d, want 0", due.Executed)
	}

	w = request(t, s.Router(), http.MethodGet, "/api/v1/recurrences/"+created.ID, "")
	if w.Code != 200 {
		t.Fatalf("get recurrence: %d %s", w.Code, w.Body.String())
	}
	var got domain.Recurrence
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Active || got.RemainingRepetitions != 0 {
		t.Fatalf("monthly recurrence should be exhausted: %+v", got)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences/"+created.ID+"/run", ""); w.Code != http.StatusConflict {
		t.Fatalf("inactive run should return 409: %d %s", w.Code, w.Body.String())
	}

	txs, err := st.ListTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Each transaction group stores two mirrored journal lines.
	if len(txs) != 10 {
		t.Fatalf("transactions = %d, want 10", len(txs))
	}
}

func TestReportDateRangesAndNewReports(t *testing.T) {
	s, st := newTestServer(t)
	ctx := context.Background()
	wallet, err := st.CreateAccount(ctx, domain.Account{Name: "wallet", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	external, err := st.CreateAccount(ctx, domain.Account{Name: "external", Type: domain.AccountRevenue, Currency: "CNY", IncludeNetWorth: false, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	food, err := st.CreateAccount(ctx, domain.Account{Name: "food", Type: domain.AccountExpense, Currency: "CNY", IncludeNetWorth: false, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	tag, err := st.CreateTag(ctx, domain.Tag{Name: "groceries"})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := st.CreateCategory(ctx, domain.Category{Name: "groceries"})
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) {
		t.Helper()
		if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
			t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
		}
	}
	// Deposit 100 into wallet on Jan 10 (source is the receiving account).
	post(`{"type":"deposit","source_id":"` + wallet.ID + `","target_id":"` + external.ID + `","amount":"100.00","currency":"CNY","date":"2026-01-10T00:00:00Z"}`)
	// Withdrawal 30 from wallet on Feb 15 tagged groceries.
	post(`{"type":"withdrawal","source_id":"` + wallet.ID + `","target_id":"` + food.ID + `","amount":"30.00","currency":"CNY","date":"2026-02-15T00:00:00Z","category_id":"` + cat.ID + `","tag_ids":["` + tag.ID + `"]}`)
	// Withdrawal 10 from wallet on Mar 5.
	post(`{"type":"withdrawal","source_id":"` + wallet.ID + `","target_id":"` + food.ID + `","amount":"10.00","currency":"CNY","date":"2026-03-05T00:00:00Z"}`)

	// Summary with date range.
	w := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary?date_from=2026-02-01&date_to=2026-02-28", "")
	if w.Code != 200 {
		t.Fatalf("summary: %d %s", w.Code, w.Body.String())
	}
	var summary struct {
		Income           string `json:"income"`
		Expense          string `json:"expense"`
		TransactionCount int    `json:"transaction_count"`
		NetWorth         string `json:"net_worth"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Income != "0.00" || summary.Expense != "30.00" || summary.TransactionCount != 1 || summary.NetWorth != "60.00" {
		t.Fatalf("unexpected ranged summary: %+v", summary)
	}

	// Categories with date range exclude the March transaction.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/reports/categories?date_from=2026-02-01&date_to=2026-02-28", "")
	if w.Code != 200 {
		t.Fatalf("categories: %d %s", w.Code, w.Body.String())
	}
	var categories struct {
		Expense map[string]string `json:"expense_by_category"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &categories); err != nil {
		t.Fatal(err)
	}
	if categories.Expense[cat.ID] != "30.00" || len(categories.Expense) != 1 {
		t.Fatalf("unexpected ranged categories: %+v", categories)
	}

	// Monthly with date range only includes February.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/reports/monthly?date_from=2026-02-01&date_to=2026-02-28", "")
	if w.Code != 200 {
		t.Fatalf("monthly: %d %s", w.Code, w.Body.String())
	}
	var monthly map[string]map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &monthly); err != nil {
		t.Fatal(err)
	}
	if len(monthly) != 1 || monthly["2026-02"]["expense"] != "30.00" {
		t.Fatalf("unexpected ranged monthly: %+v", monthly)
	}

	// Account report for February.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/reports/accounts?date_from=2026-02-01&date_to=2026-02-28", "")
	if w.Code != 200 {
		t.Fatalf("accounts report: %d %s", w.Code, w.Body.String())
	}
	var accountReport struct {
		Accounts []struct {
			AccountID string `json:"account_id"`
			Inflow    string `json:"inflow"`
			Outflow   string `json:"outflow"`
			NetChange string `json:"net_change"`
			Balance   string `json:"balance"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &accountReport); err != nil {
		t.Fatal(err)
	}
	rows := map[string]struct{ inflow, outflow, net, balance string }{}
	for _, row := range accountReport.Accounts {
		rows[row.AccountID] = struct{ inflow, outflow, net, balance string }{row.Inflow, row.Outflow, row.NetChange, row.Balance}
	}
	if r := rows[wallet.ID]; r.outflow != "30.00" || r.net != "-30.00" || r.balance != "60.00" {
		t.Fatalf("wallet row: %+v", r)
	}
	if r := rows[food.ID]; r.inflow != "30.00" || r.net != "30.00" {
		t.Fatalf("food row: %+v", r)
	}

	// Tag report for February.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/reports/tags?date_from=2026-02-01&date_to=2026-02-28", "")
	if w.Code != 200 {
		t.Fatalf("tags report: %d %s", w.Code, w.Body.String())
	}
	var tagReport struct {
		ExpenseByTag map[string]string `json:"expense_by_tag"`
		TagNames     map[string]string `json:"tag_names"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tagReport); err != nil {
		t.Fatal(err)
	}
	if tagReport.ExpenseByTag[tag.ID] != "30.00" || tagReport.TagNames[tag.ID] != "groceries" {
		t.Fatalf("unexpected tag report: %+v", tagReport)
	}

	// Net worth trend across Jan-Mar.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/reports/net-worth?date_from=2026-01-01&date_to=2026-03-31&interval=month", "")
	if w.Code != 200 {
		t.Fatalf("net worth report: %d %s", w.Code, w.Body.String())
	}
	var netWorth struct {
		Current string `json:"current_net_worth"`
		Points  []struct {
			Date     string `json:"date"`
			NetWorth string `json:"net_worth"`
		} `json:"points"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &netWorth); err != nil {
		t.Fatal(err)
	}
	wantPoints := []struct{ date, value string }{
		{"2026-01-31", "100.00"}, {"2026-02-28", "70.00"}, {"2026-03-31", "60.00"},
	}
	if netWorth.Current != "60.00" || len(netWorth.Points) != len(wantPoints) {
		t.Fatalf("unexpected net worth: %+v", netWorth)
	}
	for i, want := range wantPoints {
		if netWorth.Points[i].Date != want.date || netWorth.Points[i].NetWorth != want.value {
			t.Fatalf("point %d = %+v, want %+v", i, netWorth.Points[i], want)
		}
	}

	// Invalid date range.
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary?date_from=2026-03-01&date_to=2026-02-01", ""); w.Code != 400 {
		t.Fatalf("invalid range should be 400: %d %s", w.Code, w.Body.String())
	}
}

func TestCSVImportMappingNamesDuplicatesAndExportFilters(t *testing.T) {
	s, st := newTestServer(t)
	ctx := context.Background()
	bank, err := st.CreateAccount(ctx, domain.Account{Name: "Bank Account", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	groceries, err := st.CreateAccount(ctx, domain.Account{Name: "Groceries", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	csvBody := "Type,Date,Description,Amount,Currency Code,Source Account,Destination Account,Category,Tags,Notes,Cleared\n" +
		"withdrawal,2026-01-05,lunch,\"1,200.50\",cny,Bank Account,Groceries,Dining,food;work,team lunch,yes\n" +
		"withdrawal,2026-01-05,lunch,\"1,200.50\",cny,Bank Account,Groceries,Dining,food;work,team lunch,yes\n" +
		"withdrawal,2026-02-05,dinner,30,cny,Bank Account,Groceries,Dining,food,,\n"
	postImport := func() importSummary {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/import", strings.NewReader(csvBody))
		w := httptest.NewRecorder()
		s.Router().ServeHTTP(w, req)
		if w.Code != 201 {
			t.Fatalf("import: %d %s", w.Code, w.Body.String())
		}
		var summary importSummary
		if err := json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
			t.Fatal(err)
		}
		return summary
	}
	summary := postImport()
	if summary.TotalRows != 3 || summary.ImportedTransactions != 2 || summary.SkippedDuplicates != 1 || len(summary.Errors) != 0 {
		t.Fatalf("unexpected import summary: %+v", summary)
	}
	if len(summary.CreatedCategories) != 1 || summary.CreatedCategories[0] != "Dining" {
		t.Fatalf("created categories: %v", summary.CreatedCategories)
	}
	if len(summary.CreatedTags) != 2 {
		t.Fatalf("created tags: %v", summary.CreatedTags)
	}

	// Re-importing the same file skips every row as duplicate.
	again := postImport()
	if again.ImportedTransactions != 0 || again.SkippedDuplicates != 3 {
		t.Fatalf("re-import summary: %+v", again)
	}

	txs, err := st.ListTransactions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 4 {
		t.Fatalf("journal lines = %d, want 4", len(txs))
	}
	found := false
	for _, tx := range txs {
		if tx.Description == "lunch" {
			found = true
			if tx.CategoryID == "" || len(tx.TagIDs) != 2 || tx.Notes != "team lunch" || !tx.Cleared {
				t.Fatalf("imported metadata missing: %+v", tx)
			}
			if tx.SourceID != bank.ID || tx.TargetID != groceries.ID {
				t.Fatalf("name resolution failed: %+v", tx)
			}
		}
	}
	if !found {
		t.Fatal("lunch transaction not imported")
	}

	// Filtered export returns one row per group and respects filters.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/export?account_id="+bank.ID+"&date_from=2026-01-01&date_to=2026-01-31&type=withdrawal", nil)
	w := httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("export: %d %s", w.Code, w.Body.String())
	}
	rows := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(rows) != 2 {
		t.Fatalf("exported lines = %d, want header + 1 row: %s", len(rows), w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "lunch") || strings.Contains(w.Body.String(), "dinner") {
		t.Fatalf("unexpected export body: %s", w.Body.String())
	}
}

func TestWebhooksDeliveriesNotificationsAndBudgetAlert(t *testing.T) {
	s, st := newTestServer(t)
	var mu sync.Mutex
	var received []string
	var secrets []string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Event string `json:"event"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		received = append(received, body.Event)
		secrets = append(secrets, r.Header.Get("X-Webhook-Secret"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer receiver.Close()
	countEvent := func(event string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, e := range received {
			if e == event {
				n++
			}
		}
		return n
	}

	// Webhook subscribed to all events.
	w := request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"all","url":"`+receiver.URL+`","secret":"topsecret"}`)
	if w.Code != 201 {
		t.Fatalf("create webhook: %d %s", w.Code, w.Body.String())
	}
	var hookAll domain.Webhook
	if err := json.Unmarshal(w.Body.Bytes(), &hookAll); err != nil {
		t.Fatal(err)
	}
	if !hookAll.Active || len(hookAll.Events) != 0 || hookAll.Secret != "topsecret" {
		t.Fatalf("unexpected webhook: %+v", hookAll)
	}

	// Filtered webhook for recurrence events only.
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"rec","url":"`+receiver.URL+`","events":["recurrence.executed"]}`)
	if w.Code != 201 {
		t.Fatalf("create filtered webhook: %d %s", w.Code, w.Body.String())
	}
	var hookRec domain.Webhook
	if err := json.Unmarshal(w.Body.Bytes(), &hookRec); err != nil {
		t.Fatal(err)
	}

	// Validation.
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"bad","url":"ftp://example.com"}`); w.Code != 400 {
		t.Fatalf("bad url should fail: %d %s", w.Code, w.Body.String())
	}

	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+src.ID+`","target_id":"`+target.ID+`","amount":"5.00","currency":"CNY","description":"tea"}`); w.Code != 201 {
		t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
	}
	if countEvent("transaction.created") != 1 {
		t.Fatalf("expected one transaction.created delivery, got %v", received)
	}
	mu.Lock()
	if len(secrets) == 0 || secrets[0] != "topsecret" {
		t.Fatalf("webhook secret header missing: %v", secrets)
	}
	mu.Unlock()

	// Test endpoint delivers webhook.test regardless of event filters.
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks/"+hookAll.ID+"/test", "")
	if w.Code != 200 {
		t.Fatalf("test webhook: %d %s", w.Code, w.Body.String())
	}
	var testDelivery domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &testDelivery); err != nil {
		t.Fatal(err)
	}
	if !testDelivery.Success || testDelivery.StatusCode != 200 || testDelivery.Event != "webhook.test" {
		t.Fatalf("unexpected test delivery: %+v", testDelivery)
	}
	if countEvent("webhook.test") != 1 {
		t.Fatalf("test event not delivered: %v", received)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hookAll.ID+"/deliveries", "")
	if w.Code != 200 {
		t.Fatalf("deliveries: %d %s", w.Code, w.Body.String())
	}
	var deliveries []domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &deliveries); err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(deliveries))
	}
	// Filtered hook should not have received transaction.created.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hookRec.ID+"/deliveries", "")
	var recDeliveries []domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &recDeliveries); err != nil {
		t.Fatal(err)
	}
	if len(recDeliveries) != 0 {
		t.Fatalf("filtered hook deliveries = %d, want 0", len(recDeliveries))
	}

	// Budget over-budget creates a notification and emits budget.over_budget.
	budgetBody := `{"name":"snacks","amount":"10.00","currency":"CNY","start_date":"2026-01-01T00:00:00Z","end_date":"2026-01-31T23:59:59Z"}`
	w = request(t, s.Router(), http.MethodPost, "/api/v1/budgets", budgetBody)
	if w.Code != 201 {
		t.Fatalf("create budget: %d %s", w.Code, w.Body.String())
	}
	var budget domain.BudgetLimit
	if err := json.Unmarshal(w.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+src.ID+`","target_id":"`+target.ID+`","amount":"15.00","currency":"CNY","date":"2026-01-15T00:00:00Z","budget_id":"`+budget.ID+`"}`); w.Code != 201 {
		t.Fatalf("create budgeted tx: %d %s", w.Code, w.Body.String())
	}
	if countEvent("budget.over_budget") != 1 {
		t.Fatalf("budget.over_budget not delivered: %v", received)
	}

	// Recurrence execution emits recurrence.executed and creates notification.
	recBody := `{"name":"rent","type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"100.00","currency":"CNY","start_date":"2026-02-01","repeat_type":"monthly","remaining_repetitions":1}`
	w = request(t, s.Router(), http.MethodPost, "/api/v1/recurrences", recBody)
	if w.Code != 201 {
		t.Fatalf("create recurrence: %d %s", w.Code, w.Body.String())
	}
	var rec domain.Recurrence
	if err := json.Unmarshal(w.Body.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/recurrences/"+rec.ID+"/run", ""); w.Code != 200 {
		t.Fatalf("run recurrence: %d %s", w.Code, w.Body.String())
	}
	// Delivered to both the catch-all hook and the recurrence-only hook.
	if countEvent("recurrence.executed") != 2 {
		t.Fatalf("recurrence.executed deliveries: %v", received)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hookRec.ID+"/deliveries", "")
	if err := json.Unmarshal(w.Body.Bytes(), &recDeliveries); err != nil {
		t.Fatal(err)
	}
	if len(recDeliveries) != 1 || recDeliveries[0].Event != "recurrence.executed" {
		t.Fatalf("filtered hook deliveries: %+v", recDeliveries)
	}

	// Notifications include recurrence and budget alerts.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/notifications?unread=true", "")
	if w.Code != 200 {
		t.Fatalf("list notifications: %d %s", w.Code, w.Body.String())
	}
	var notifications []domain.Notification
	if err := json.Unmarshal(w.Body.Bytes(), &notifications); err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	for _, n := range notifications {
		titles[n.Title] = true
	}
	if !titles["Recurrence executed: rent"] || !titles["Budget exceeded: snacks"] {
		t.Fatalf("missing notifications: %v", titles)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/notifications/read-all", ""); w.Code != 204 {
		t.Fatalf("read all: %d", w.Code)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/notifications?unread=true", "")
	if err := json.Unmarshal(w.Body.Bytes(), &notifications); err != nil {
		t.Fatal(err)
	}
	if len(notifications) != 0 {
		t.Fatalf("unread notifications after read-all: %d", len(notifications))
	}

	// Failed deliveries are recorded and produce an error notification.
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer failing.Close()
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"failing","url":"`+failing.URL+`","events":["transaction.created"]}`)
	if w.Code != 201 {
		t.Fatalf("create failing webhook: %d %s", w.Code, w.Body.String())
	}
	var hookFail domain.Webhook
	if err := json.Unmarshal(w.Body.Bytes(), &hookFail); err != nil {
		t.Fatal(err)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+src.ID+`","target_id":"`+target.ID+`","amount":"1.00","currency":"CNY"}`); w.Code != 201 {
		t.Fatalf("create tx for failing webhook: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hookFail.ID+"/deliveries", "")
	var failDeliveries []domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &failDeliveries); err != nil {
		t.Fatal(err)
	}
	if len(failDeliveries) != 1 || failDeliveries[0].Success || failDeliveries[0].StatusCode != 500 || failDeliveries[0].Error == "" || failDeliveries[0].Attempts != 3 {
		t.Fatalf("unexpected failing deliveries: %+v", failDeliveries)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/notifications?unread=true", "")
	if !strings.Contains(w.Body.String(), "Webhook delivery failed") {
		t.Fatalf("expected webhook failure notification: %s", w.Body.String())
	}

	// Delete webhook removes deliveries.
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/webhooks/"+hookAll.ID, ""); w.Code != 204 {
		t.Fatalf("delete webhook: %d", w.Code)
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hookAll.ID, ""); w.Code != 404 {
		t.Fatalf("deleted webhook should be 404: %d", w.Code)
	}
}

func TestMultiUserIsolationRolesAndProfile(t *testing.T) {
	s, _ := newTestServer(t)
	s.store.RequireAuth(true)
	h := s.Router()

	register := func(email string) map[string]any {
		t.Helper()
		w := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"`+email+`","password":"password123"}`)
		if w.Code != 201 {
			t.Fatalf("register %s: %d %s", email, w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	login := func(email string) string {
		t.Helper()
		w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"password123"}`)
		if w.Code != 200 {
			t.Fatalf("login %s: %d %s", email, w.Code, w.Body.String())
		}
		var out struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Token == "" {
			t.Fatalf("login response: %s", w.Body.String())
		}
		return out.Token
	}
	authed := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	first := register("admin@example.com")
	if first["role"] != "admin" {
		t.Fatalf("first user should be admin: %v", first)
	}
	second := register("user@example.com")
	if second["role"] != "user" {
		t.Fatalf("second user should be regular user: %v", second)
	}
	adminToken := login("admin@example.com")
	userToken := login("user@example.com")

	// Profile endpoint.
	w := authed(adminToken, http.MethodGet, "/api/v1/auth/me", "")
	if w.Code != 200 {
		t.Fatalf("me: %d %s", w.Code, w.Body.String())
	}
	var me domain.User
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil || me.Email != "admin@example.com" || me.Role != "admin" {
		t.Fatalf("unexpected me: %s %v", w.Body.String(), err)
	}
	if w := authed(userToken, http.MethodGet, "/api/v1/auth/me", ""); !strings.Contains(w.Body.String(), `"role":"user"`) {
		t.Fatalf("user me: %s", w.Body.String())
	}

	// Admin user management.
	if w := authed(userToken, http.MethodGet, "/api/v1/users", ""); w.Code != 403 {
		t.Fatalf("regular user listing users should be 403: %d %s", w.Code, w.Body.String())
	}
	w = authed(adminToken, http.MethodGet, "/api/v1/users", "")
	if w.Code != 200 {
		t.Fatalf("admin list users: %d %s", w.Code, w.Body.String())
	}
	var users []domain.User
	if err := json.Unmarshal(w.Body.Bytes(), &users); err != nil || len(users) != 2 {
		t.Fatalf("users: %s %v", w.Body.String(), err)
	}
	w = authed(adminToken, http.MethodPost, "/api/v1/users", `{"email":"third@example.com","password":"password123"}`)
	if w.Code != 201 {
		t.Fatalf("admin create user: %d %s", w.Code, w.Body.String())
	}
	var third domain.User
	if err := json.Unmarshal(w.Body.Bytes(), &third); err != nil || third.Role != "user" {
		t.Fatalf("created user: %s %v", w.Body.String(), err)
	}
	if w := authed(adminToken, http.MethodPut, "/api/v1/users/"+third.ID, `{"role":"admin"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"role":"admin"`) {
		t.Fatalf("promote user: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodPut, "/api/v1/users/"+third.ID, `{"role":"user"}`); w.Code != 200 {
		t.Fatalf("demote user: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodDelete, "/api/v1/users/"+third.ID, ""); w.Code != 204 {
		t.Fatalf("delete user: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodDelete, "/api/v1/users/"+me.ID, ""); w.Code != 400 {
		t.Fatalf("self delete should fail: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodPut, "/api/v1/users/"+me.ID, `{"role":"user"}`); w.Code != 400 {
		t.Fatalf("demoting last admin should fail: %d %s", w.Code, w.Body.String())
	}

	// Each user only sees their own accounts, even with the same names.
	createAccount := func(token, name string) domain.Account {
		t.Helper()
		w := authed(token, http.MethodPost, "/api/v1/accounts", `{"name":"`+name+`","type":"asset","currency":"CNY"}`)
		if w.Code != 201 {
			t.Fatalf("create account %s: %d %s", name, w.Code, w.Body.String())
		}
		var a domain.Account
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	adminSrc := createAccount(adminToken, "Admin Bank")
	adminExp := createAccount(adminToken, "Admin Shop")
	userSrc := createAccount(userToken, "User Bank")
	userExp := createAccount(userToken, "User Shop")
	if adminSrc.ID == userSrc.ID {
		t.Fatal("accounts should have distinct IDs")
	}
	listAccounts := func(token string) []domain.Account {
		t.Helper()
		w := authed(token, http.MethodGet, "/api/v1/accounts", "")
		if w.Code != 200 {
			t.Fatalf("list accounts: %d %s", w.Code, w.Body.String())
		}
		var out []domain.Account
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := listAccounts(adminToken); len(got) != 2 || got[0].Name == "User Bank" || got[1].Name == "User Bank" {
		t.Fatalf("admin accounts leaked: %+v", got)
	}
	if got := listAccounts(userToken); len(got) != 2 {
		t.Fatalf("user accounts: %+v", got)
	}
	if w := authed(userToken, http.MethodGet, "/api/v1/accounts/"+adminSrc.ID, ""); w.Code != 404 {
		t.Fatalf("cross-user account get should be 404: %d %s", w.Code, w.Body.String())
	}

	// Cross-user transaction reference is rejected; own transactions are isolated.
	if w := authed(userToken, http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+adminSrc.ID+`","target_id":"`+userExp.ID+`","amount":"5.00","currency":"CNY"}`); w.Code != 400 {
		t.Fatalf("cross-user transaction should fail: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+adminSrc.ID+`","target_id":"`+adminExp.ID+`","amount":"20.00","currency":"CNY","description":"admin lunch"}`); w.Code != 201 {
		t.Fatalf("admin tx: %d %s", w.Code, w.Body.String())
	}
	if w := authed(userToken, http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+userSrc.ID+`","target_id":"`+userExp.ID+`","amount":"7.00","currency":"CNY","description":"user lunch"}`); w.Code != 201 {
		t.Fatalf("user tx: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodGet, "/api/v1/transactions", ""); strings.Contains(w.Body.String(), "user lunch") || !strings.Contains(w.Body.String(), "admin lunch") {
		t.Fatalf("admin transactions: %s", w.Body.String())
	}
	if w := authed(userToken, http.MethodGet, "/api/v1/transactions", ""); strings.Contains(w.Body.String(), "admin lunch") || !strings.Contains(w.Body.String(), "user lunch") {
		t.Fatalf("user transactions: %s", w.Body.String())
	}

	// Categories and tags can share names across users but remain isolated.
	for _, token := range []string{adminToken, userToken} {
		if w := authed(token, http.MethodPost, "/api/v1/categories", `{"name":"Food"}`); w.Code != 201 {
			t.Fatalf("same category name should be allowed per user: %d %s", w.Code, w.Body.String())
		}
		if w := authed(token, http.MethodPost, "/api/v1/tags", `{"name":"urgent"}`); w.Code != 201 {
			t.Fatalf("same tag name should be allowed per user: %d %s", w.Code, w.Body.String())
		}
	}
	if w := authed(userToken, http.MethodGet, "/api/v1/categories", ""); strings.Count(w.Body.String(), `"name":"Food"`) != 1 {
		t.Fatalf("user categories: %s", w.Body.String())
	}

	// Reports and ledger checks only cover the caller's data.
	w = authed(adminToken, http.MethodGet, "/api/v1/reports/summary", "")
	var adminSummary struct {
		Expense          string `json:"expense"`
		TransactionCount int    `json:"transaction_count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &adminSummary); err != nil || adminSummary.Expense != "20.00" || adminSummary.TransactionCount != 1 {
		t.Fatalf("admin summary: %s", w.Body.String())
	}
	w = authed(userToken, http.MethodGet, "/api/v1/reports/summary", "")
	var userSummary struct {
		Expense          string `json:"expense"`
		TransactionCount int    `json:"transaction_count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &userSummary); err != nil || userSummary.Expense != "7.00" || userSummary.TransactionCount != 1 {
		t.Fatalf("user summary: %s", w.Body.String())
	}
	w = authed(userToken, http.MethodGet, "/api/v1/ledger/check", "")
	var check struct {
		OK              bool `json:"ok"`
		CheckedAccounts int  `json:"checked_accounts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &check); err != nil || !check.OK || check.CheckedAccounts != 2 {
		t.Fatalf("user ledger check: %s", w.Body.String())
	}

	// Rules, budgets, recurrences and notifications are isolated.
	if w := authed(adminToken, http.MethodPost, "/api/v1/rules", `{"name":"admin rule","field":"description","operator":"contains","value":"lunch","action_field":"category_id","action_value":"x"}`); w.Code != 201 {
		t.Fatalf("admin rule: %d %s", w.Code, w.Body.String())
	}
	if w := authed(userToken, http.MethodGet, "/api/v1/rules", ""); strings.Contains(w.Body.String(), "admin rule") {
		t.Fatalf("rules leaked: %s", w.Body.String())
	}
	if w := authed(userToken, http.MethodPost, "/api/v1/budgets", `{"name":"user budget","amount":"50","currency":"CNY","start_date":"2026-01-01T00:00:00Z","end_date":"2026-01-31T23:59:59Z"}`); w.Code != 201 {
		t.Fatalf("user budget: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodGet, "/api/v1/budgets", ""); strings.Contains(w.Body.String(), "user budget") {
		t.Fatalf("budgets leaked: %s", w.Body.String())
	}
	recBody := `{"name":"user rent","type":"withdrawal","source_id":"` + userSrc.ID + `","target_id":"` + userExp.ID + `","amount":"1.00","currency":"CNY","start_date":"2026-06-01","repeat_type":"monthly","remaining_repetitions":1}`
	if w := authed(userToken, http.MethodPost, "/api/v1/recurrences", recBody); w.Code != 201 {
		t.Fatalf("user recurrence: %d %s", w.Code, w.Body.String())
	}
	if w := authed(adminToken, http.MethodGet, "/api/v1/recurrences", ""); strings.Contains(w.Body.String(), "user rent") {
		t.Fatalf("recurrences leaked: %s", w.Body.String())
	}
	if w := authed(userToken, http.MethodPost, "/api/v1/recurrences/run-due?as_of=2026-07-01", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"executed":1`) {
		t.Fatalf("user run-due: %d %s", w.Code, w.Body.String())
	}
	w = authed(userToken, http.MethodGet, "/api/v1/notifications", "")
	if !strings.Contains(w.Body.String(), "Recurrence executed: user rent") {
		t.Fatalf("user notifications: %s", w.Body.String())
	}
	w = authed(adminToken, http.MethodGet, "/api/v1/notifications", "")
	if strings.Contains(w.Body.String(), "user rent") {
		t.Fatalf("notifications leaked: %s", w.Body.String())
	}
}

func TestFirstUserClaimsLegacyData(t *testing.T) {
	s, st := newTestServer(t)
	st.RequireAuth(true)
	ctx := context.Background()
	if _, err := st.CreateAccount(ctx, domain.Account{Name: "legacy", Type: domain.AccountAsset, Currency: "CNY", Active: true}); err != nil {
		t.Fatal(err)
	}
	h := s.Router()
	if w := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"first@example.com","password":"password123"}`); w.Code != 201 {
		t.Fatalf("register first: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"second@example.com","password":"password123"}`); w.Code != 201 {
		t.Fatalf("register second: %d %s", w.Code, w.Body.String())
	}
	login := func(email string) string {
		t.Helper()
		w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"password123"}`)
		var out struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Token == "" {
			t.Fatalf("login: %s", w.Body.String())
		}
		return out.Token
	}
	list := func(token string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("list accounts: %d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	firstToken := login("first@example.com")
	secondToken := login("second@example.com")
	if !strings.Contains(list(firstToken), "legacy") {
		t.Fatalf("first admin should own legacy data: %s", list(firstToken))
	}
	if strings.Contains(list(secondToken), "legacy") {
		t.Fatalf("second user should not see legacy data: %s", list(secondToken))
	}
}

func TestListPaginationSearchSortAndLedgerRepair(t *testing.T) {
	s, st := newTestServer(t)
	ctx := context.Background()
	wallet, err := st.CreateAccount(ctx, domain.Account{Name: "Alpha Wallet", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	shop, err := st.CreateAccount(ctx, domain.Account{Name: "Beta Shop", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	card, err := st.CreateAccount(ctx, domain.Account{Name: "Card", Type: domain.AccountCreditCard, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if card.Type != domain.AccountCreditCard {
		t.Fatalf("credit card type not preserved: %+v", card)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/accounts", `{"name":"Bad","type":"crypto","currency":"CNY"}`); w.Code != 400 {
		t.Fatalf("invalid account type should fail: %d %s", w.Code, w.Body.String())
	}
	create := func(desc, amount, date string) {
		t.Helper()
		body := `{"type":"withdrawal","source_id":"` + wallet.ID + `","target_id":"` + shop.ID + `","amount":"` + amount + `","currency":"CNY","description":"` + desc + `","date":"` + date + `"}`
		if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
			t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
		}
	}
	create("coffee", "5.00", "2026-01-02T00:00:00Z")
	create("rent", "100.00", "2026-01-03T00:00:00Z")
	create("coffee beans", "15.00", "2026-01-04T00:00:00Z")

	// Search + sort + pagination returns a page with X-Total-Count.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions?search=coffee&sort=amount&order=desc&limit=1", nil)
	w := httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("search list: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Total-Count") != "4" { // two journal lines per matching group
		t.Fatalf("X-Total-Count = %q, want 4", w.Header().Get("X-Total-Count"))
	}
	var page []domain.Transaction
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Description != "coffee beans" || page[0].Amount.String() != "15.00" {
		t.Fatalf("unexpected page: %+v", page)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/transactions?search=coffee&sort=amount&order=desc&limit=1&offset=2", nil)
	w = httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Description != "coffee" {
		t.Fatalf("unexpected second page: %+v", page)
	}

	// Account search and sort.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/accounts?search=alpha&sort=name", nil)
	w = httptest.NewRecorder()
	s.Router().ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("X-Total-Count") != "1" || !strings.Contains(w.Body.String(), "Alpha Wallet") {
		t.Fatalf("account search: %d %s %v", w.Code, w.Body.String(), w.Header())
	}

	// Corrupt a balance then repair it from the ledger.
	if err := st.UpdateBalance(ctx, wallet.ID, decimal.RequireFromString("50")); err != nil {
		t.Fatal(err)
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/ledger/repair", "")
	if w.Code != 200 {
		t.Fatalf("repair: %d %s", w.Code, w.Body.String())
	}
	var repair struct {
		Repaired int `json:"repaired"`
		Changes  []struct {
			AccountID  string `json:"account_id"`
			OldBalance string `json:"old_balance"`
			NewBalance string `json:"new_balance"`
		} `json:"changes"`
		Check struct {
			OK bool `json:"ok"`
		} `json:"check"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &repair); err != nil {
		t.Fatal(err)
	}
	if repair.Repaired != 1 || len(repair.Changes) != 1 || !repair.Check.OK {
		t.Fatalf("unexpected repair result: %+v", repair)
	}
	if repair.Changes[0].NewBalance != "-120.00" || repair.Changes[0].OldBalance != "-70.00" {
		t.Fatalf("unexpected repair change: %+v", repair.Changes[0])
	}
	repaired, err := st.GetAccount(ctx, wallet.ID)
	if err != nil || repaired.Balance != "-120.00" {
		t.Fatalf("balance after repair: %+v %v", repaired, err)
	}
}

func TestTransactionLinksReconcileAndUpdate(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")
	create := func(desc string) []domain.Transaction {
		t.Helper()
		body := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + target.ID + `","amount":"10.00","currency":"CNY","description":"` + desc + `"}`
		w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
		if w.Code != 201 {
			t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
		}
		var lines []domain.Transaction
		if err := json.Unmarshal(w.Body.Bytes(), &lines); err != nil || len(lines) != 2 {
			t.Fatalf("create response: %s %v", w.Body.String(), err)
		}
		return lines
	}
	first := create("first")
	second := create("second")

	// PUT updates metadata and tags for the whole group.
	w := request(t, s.Router(), http.MethodPut, "/api/v1/transactions/"+first[0].ID, `{"description":"updated","notes":"note","reconciled":true}`)
	if w.Code != 200 {
		t.Fatalf("update transaction: %d %s", w.Code, w.Body.String())
	}
	var updated domain.Transaction
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Description != "updated" || updated.Notes != "note" || !updated.Reconciled || !updated.Cleared {
		t.Fatalf("unexpected updated tx: %+v", updated)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[1].ID, "")
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Description != "updated" || !updated.Reconciled || !updated.Cleared {
		t.Fatalf("sibling line not updated: %+v", updated)
	}

	// Reconcile toggle affects the group.
	w = request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/reconcile", `{"reconciled":false}`)
	if w.Code != 200 {
		t.Fatalf("unreconcile: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Reconciled || updated.Cleared {
		t.Fatalf("expected unreconciled: %+v", updated)
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/reconcile", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"reconciled":true`) || !strings.Contains(w.Body.String(), `"cleared":true`) {
		t.Fatalf("reconcile: %d %s", w.Code, w.Body.String())
	}

	// Links between groups.
	linkBody := func(from, to, typ string) string {
		return `{"from_id":"` + from + `","to_id":"` + to + `","link_type":"` + typ + `","notes":"refund"}`
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transaction-links", linkBody(first[0].ID, first[1].ID, "related")); w.Code != 400 {
		t.Fatalf("same-group link should fail: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/transaction-links", linkBody(first[0].ID, second[0].ID, "refund"))
	if w.Code != 201 {
		t.Fatalf("create link: %d %s", w.Code, w.Body.String())
	}
	var link domain.TransactionLink
	if err := json.Unmarshal(w.Body.Bytes(), &link); err != nil {
		t.Fatal(err)
	}
	if link.LinkType != "refund" || link.FromID != first[0].ID || link.ToID != second[0].ID {
		t.Fatalf("unexpected link: %+v", link)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transaction-links", linkBody(first[0].ID, second[0].ID, "refund")); w.Code != 409 {
		t.Fatalf("duplicate link should be 409: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transaction-links/"+link.ID, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"link_type":"refund"`) {
		t.Fatalf("get link: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/transaction-links/missing", ""); w.Code != 404 {
		t.Fatalf("missing link should be 404: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID+"/links", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"link_type":"refund"`) {
		t.Fatalf("transaction links: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID, "")
	if !strings.Contains(w.Body.String(), `"links":[{`) {
		t.Fatalf("get transaction should embed links: %s", w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transaction-links?transaction_id="+second[0].ID+"&link_type=refund", "")
	if w.Code != 200 || w.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("list links: %d %s %v", w.Code, w.Body.String(), w.Header())
	}
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/transaction-links/"+link.ID, ""); w.Code != 204 {
		t.Fatalf("delete link: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID+"/links", "")
	if strings.Contains(w.Body.String(), link.ID) {
		t.Fatalf("link still present: %s", w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/transaction-links/"+link.ID, ""); w.Code != 404 {
		t.Fatalf("deleted link should be 404: %d %s", w.Code, w.Body.String())
	}
}

func TestWebhookRedelivery(t *testing.T) {
	s, _ := newTestServer(t)
	var mu sync.Mutex
	count := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	w := request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"receiver","url":"`+receiver.URL+`"}`)
	if w.Code != 201 {
		t.Fatalf("create webhook: %d %s", w.Code, w.Body.String())
	}
	var hook domain.Webhook
	if err := json.Unmarshal(w.Body.Bytes(), &hook); err != nil {
		t.Fatal(err)
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/test", "")
	if w.Code != 200 {
		t.Fatalf("test webhook: %d %s", w.Code, w.Body.String())
	}
	var first domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/deliveries/"+first.ID+"/redeliver", "")
	if w.Code != 200 {
		t.Fatalf("redeliver: %d %s", w.Code, w.Body.String())
	}
	var second domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if !second.Success || second.Event != "webhook.test" || second.ID == first.ID {
		t.Fatalf("unexpected redelivery: %+v", second)
	}
	mu.Lock()
	got := count
	mu.Unlock()
	if got != 2 {
		t.Fatalf("receiver count = %d, want 2", got)
	}
	w = request(t, s.Router(), http.MethodGet, "/api/v1/webhooks/"+hook.ID+"/deliveries", "")
	var deliveries []domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &deliveries); err != nil || len(deliveries) != 2 {
		t.Fatalf("deliveries: %s %v", w.Body.String(), err)
	}
}

func TestTransactionSplits(t *testing.T) {
	s, st := newTestServer(t)
	wallet := createTestAccount(t, st, "wallet")
	groceries := createTestAccount(t, st, "groceries")
	dining := createTestAccount(t, st, "dining")

	createCat := func(name string) domain.Category {
		t.Helper()
		w := request(t, s.Router(), http.MethodPost, "/api/v1/categories", `{"name":"`+name+`"}`)
		if w.Code != 201 {
			t.Fatalf("create category: %d %s", w.Code, w.Body.String())
		}
		var c domain.Category
		if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	cat1 := createCat("Groceries")
	cat2 := createCat("Dining")

	createBudget := func(name, amount string) domain.BudgetLimit {
		t.Helper()
		body := `{"name":"` + name + `","amount":"` + amount + `","currency":"CNY","start_date":"2026-01-01T00:00:00Z","end_date":"2026-01-31T23:59:59Z"}`
		w := request(t, s.Router(), http.MethodPost, "/api/v1/budgets", body)
		if w.Code != 201 {
			t.Fatalf("create budget: %d %s", w.Code, w.Body.String())
		}
		var b domain.BudgetLimit
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	b1 := createBudget("Food", "50.00")
	b2 := createBudget("Restaurants", "100.00")

	body := `{"type":"withdrawal","source_id":"` + wallet.ID + `","currency":"CNY","date":"2026-01-15T10:00:00Z","description":"split purchase","splits":[` +
		`{"target_id":"` + groceries.ID + `","amount":"60.00","category_id":"` + cat1.ID + `","budget_id":"` + b1.ID + `"},` +
		`{"target_id":"` + dining.ID + `","amount":"40.00","category_id":"` + cat2.ID + `","budget_id":"` + b2.ID + `","description":"dinner"}]}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	if w.Code != 201 {
		t.Fatalf("create split tx: %d %s", w.Code, w.Body.String())
	}
	var lines []domain.Transaction
	if err := json.Unmarshal(w.Body.Bytes(), &lines); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("expected 4 journal lines, got %d: %s", len(lines), w.Body.String())
	}
	groupID := lines[0].GroupID
	for _, line := range lines {
		if line.GroupID != groupID {
			t.Fatalf("split lines must share group id")
		}
	}
	walletAfter, _ := st.GetAccount(context.Background(), wallet.ID)
	groceriesAfter, _ := st.GetAccount(context.Background(), groceries.ID)
	diningAfter, _ := st.GetAccount(context.Background(), dining.ID)
	if walletAfter.Balance != "-100.00" || groceriesAfter.Balance != "60.00" || diningAfter.Balance != "40.00" {
		t.Fatalf("unexpected balances: wallet=%s groceries=%s dining=%s", walletAfter.Balance, groceriesAfter.Balance, diningAfter.Balance)
	}

	check := request(t, s.Router(), http.MethodGet, "/api/v1/ledger/check", "")
	if check.Code != 200 || !strings.Contains(check.Body.String(), `"ok":true`) {
		t.Fatalf("ledger check failed: %d %s", check.Code, check.Body.String())
	}

	// Reports and budgets count each split pair separately.
	catReport := request(t, s.Router(), http.MethodGet, "/api/v1/reports/categories", "")
	if catReport.Code != 200 || !strings.Contains(catReport.Body.String(), `"`+cat1.ID+`":"60.00"`) || !strings.Contains(catReport.Body.String(), `"`+cat2.ID+`":"40.00"`) {
		t.Fatalf("category report: %s", catReport.Body.String())
	}
	summary := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary", "")
	if summary.Code != 200 || !strings.Contains(summary.Body.String(), `"expense":"100.00"`) {
		t.Fatalf("summary: %s", summary.Body.String())
	}
	budgets := request(t, s.Router(), http.MethodGet, "/api/v1/budgets", "")
	if !strings.Contains(budgets.Body.String(), `"spent":"60.00"`) || !strings.Contains(budgets.Body.String(), `"spent":"40.00"`) || !strings.Contains(budgets.Body.String(), `"over_budget":true`) {
		t.Fatalf("budget usage: %s", budgets.Body.String())
	}

	// Updating one split only changes its mirrored pair.
	groceryLine := lines[0]
	if groceryLine.CategoryID != cat1.ID {
		for _, line := range lines {
			if line.CategoryID == cat1.ID {
				groceryLine = line
				break
			}
		}
	}
	w = request(t, s.Router(), http.MethodPut, "/api/v1/transactions/"+groceryLine.ID, `{"description":"groceries updated","notes":"receipt"}`)
	if w.Code != 200 {
		t.Fatalf("update split: %d %s", w.Code, w.Body.String())
	}
	all, err := st.ListTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	updated := 0
	for _, line := range all {
		if line.GroupID != groupID {
			continue
		}
		if line.CategoryID == cat1.ID {
			if line.Description != "groceries updated" || line.Notes != "receipt" {
				t.Fatalf("split pair not updated: %+v", line)
			}
			updated++
		} else if line.Description != "dinner" {
			t.Fatalf("other split should keep its description: %+v", line)
		}
	}
	if updated != 2 {
		t.Fatalf("expected 2 updated lines, got %d", updated)
	}

	// CSV export emits one row per split pair.
	export := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/export?date_from=2026-01-01&date_to=2026-01-31", "")
	if export.Code != 200 {
		t.Fatalf("export: %d %s", export.Code, export.Body.String())
	}
	exportRows := strings.Split(strings.TrimSpace(export.Body.String()), "\n")
	if len(exportRows) != 3 {
		t.Fatalf("expected header + 2 split rows, got %d: %s", len(exportRows), export.Body.String())
	}

	// Deleting reverses every split pair; restoring reapplies them.
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/transactions/"+groceryLine.ID, ""); w.Code != 204 {
		t.Fatalf("delete split group: %d %s", w.Code, w.Body.String())
	}
	walletAfter, _ = st.GetAccount(context.Background(), wallet.ID)
	groceriesAfter, _ = st.GetAccount(context.Background(), groceries.ID)
	diningAfter, _ = st.GetAccount(context.Background(), dining.ID)
	if walletAfter.Balance != "0.00" || groceriesAfter.Balance != "0.00" || diningAfter.Balance != "0.00" {
		t.Fatalf("delete did not reverse all splits: %s %s %s", walletAfter.Balance, groceriesAfter.Balance, diningAfter.Balance)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+groceryLine.ID+"/restore", ""); w.Code != 204 {
		t.Fatalf("restore split group: %d %s", w.Code, w.Body.String())
	}
	walletAfter, _ = st.GetAccount(context.Background(), wallet.ID)
	groceriesAfter, _ = st.GetAccount(context.Background(), groceries.ID)
	diningAfter, _ = st.GetAccount(context.Background(), dining.ID)
	if walletAfter.Balance != "-100.00" || groceriesAfter.Balance != "60.00" || diningAfter.Balance != "40.00" {
		t.Fatalf("restore did not reapply all splits: %s %s %s", walletAfter.Balance, groceriesAfter.Balance, diningAfter.Balance)
	}

	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", `{"type":"withdrawal","source_id":"`+wallet.ID+`","target_id":"`+groceries.ID+`","amount":"10.00","currency":"CNY","splits":[{"target_id":"`+groceries.ID+`","amount":"10.00"}]}`); w.Code != 400 {
		t.Fatalf("single split should be rejected: %d %s", w.Code, w.Body.String())
	}
}

func TestAutoBudgetAndAvailableBudget(t *testing.T) {
	s, st := newTestServer(t)
	wallet := createTestAccount(t, st, "wallet")
	expense := createTestAccount(t, st, "expense")

	now := time.Now().UTC()
	lastMonth := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	lastMonthEnd := lastMonth.AddDate(0, 1, 0).Add(-time.Second)
	body := `{"name":"Auto Food","amount":"500.00","currency":"CNY","start_date":"` +
		lastMonth.Format(time.RFC3339) + `","end_date":"` + lastMonthEnd.Format(time.RFC3339) +
		`","auto_budget_type":"reset","auto_budget_amount":"600.00","auto_budget_period":"monthly"}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/budgets", body)
	if w.Code != 201 {
		t.Fatalf("create auto budget: %d %s", w.Code, w.Body.String())
	}
	var budget domain.BudgetLimit
	if err := json.Unmarshal(w.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	if budget.AutoBudgetType != "reset" || budget.AutoBudgetAmount != "600.00" || budget.AutoBudgetPeriod != "monthly" {
		t.Fatalf("unexpected auto budget fields: %+v", budget)
	}

	// Listing budgets rolls the expired period forward to the current month.
	w = request(t, s.Router(), http.MethodGet, "/api/v1/budgets", "")
	if w.Code != 200 {
		t.Fatalf("list budgets: %d %s", w.Code, w.Body.String())
	}
	var usages []budgetUsage
	if err := json.Unmarshal(w.Body.Bytes(), &usages); err != nil {
		t.Fatal(err)
	}
	if len(usages) != 1 {
		t.Fatalf("expected 1 budget, got %d", len(usages))
	}
	rolled := usages[0]
	monthStartNow := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if rolled.StartDate.UTC().Format("2006-01-02") != monthStartNow.Format("2006-01-02") {
		t.Fatalf("budget not rolled to current month: %s", rolled.StartDate)
	}
	if rolled.Amount != "600.00" {
		t.Fatalf("auto budget amount not reset: %s", rolled.Amount)
	}

	txBody := `{"type":"withdrawal","source_id":"` + wallet.ID + `","target_id":"` + expense.ID +
		`","amount":"150.00","currency":"CNY","date":"` + now.Format(time.RFC3339) + `","description":"lunch","budget_id":"` + budget.ID + `"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", txBody); w.Code != 201 {
		t.Fatalf("create budget tx: %d %s", w.Code, w.Body.String())
	}

	w = request(t, s.Router(), http.MethodGet, "/api/v1/available-budgets?currency=CNY", "")
	if w.Code != 200 {
		t.Fatalf("available budgets: %d %s", w.Code, w.Body.String())
	}
	var avail struct {
		Currency    string  `json:"currency"`
		Available   string  `json:"available"`
		Spent       string  `json:"spent"`
		Remaining   string  `json:"remaining"`
		Percent     float64 `json:"percent"`
		BudgetCount int     `json:"budget_count"`
		OverBudget  bool    `json:"over_budget"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &avail); err != nil {
		t.Fatal(err)
	}
	if avail.Currency != "CNY" || avail.Available != "600.00" || avail.Spent != "150.00" || avail.Remaining != "450.00" || avail.Percent != 25 || avail.BudgetCount != 1 || avail.OverBudget {
		t.Fatalf("unexpected available budget: %+v", avail)
	}

	if w := request(t, s.Router(), http.MethodPost, "/api/v1/budgets", `{"name":"bad","amount":"10.00","currency":"CNY","auto_budget_type":"reset","auto_budget_period":"hourly"}`); w.Code != 400 {
		t.Fatalf("invalid auto budget period should fail: %d %s", w.Code, w.Body.String())
	}
}

func TestWebhookAutomaticRetry(t *testing.T) {
	s, _ := newTestServer(t)
	var mu sync.Mutex
	calls := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("try again"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	w := request(t, s.Router(), http.MethodPost, "/api/v1/webhooks", `{"name":"flaky","url":"`+receiver.URL+`"}`)
	if w.Code != 201 {
		t.Fatalf("create webhook: %d %s", w.Code, w.Body.String())
	}
	var hook domain.Webhook
	if err := json.Unmarshal(w.Body.Bytes(), &hook); err != nil {
		t.Fatal(err)
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/test", "")
	if w.Code != 200 {
		t.Fatalf("test webhook: %d %s", w.Code, w.Body.String())
	}
	var delivery domain.WebhookDelivery
	if err := json.Unmarshal(w.Body.Bytes(), &delivery); err != nil {
		t.Fatal(err)
	}
	if !delivery.Success || delivery.Attempts != 2 || delivery.StatusCode != 200 {
		t.Fatalf("expected success on second attempt: %+v", delivery)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 2 {
		t.Fatalf("receiver calls = %d, want 2", got)
	}
}
