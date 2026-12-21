package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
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
