package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func totpCodeAt(secret string, at time.Time) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		panic(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

func TestIdenticalSplitPairsHaveDistinctIdentity(t *testing.T) {
	s, st := newTestServer(t)
	wallet := createTestAccount(t, st, "wallet")
	shop := createTestAccount(t, st, "shop")

	body := `{"type":"withdrawal","source_id":"` + wallet.ID + `","currency":"CNY","date":"2026-01-15T10:00:00Z","description":"same","splits":[` +
		`{"target_id":"` + shop.ID + `","amount":"10.00"},` +
		`{"target_id":"` + shop.ID + `","amount":"10.00"}]}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create identical splits: %d %s", w.Code, w.Body.String())
	}
	var lines []domain.Transaction
	if err := json.Unmarshal(w.Body.Bytes(), &lines); err != nil || len(lines) != 4 {
		t.Fatalf("lines: %s %v", w.Body.String(), err)
	}
	pairs := map[string]int{}
	for _, line := range lines {
		if line.PairID == "" {
			t.Fatalf("pair_id missing: %+v", line)
		}
		pairs[line.PairID]++
	}
	if len(pairs) != 2 {
		t.Fatalf("expected two distinct pair ids, got %v", pairs)
	}
	for id, count := range pairs {
		if count != 2 {
			t.Fatalf("pair %s has %d lines, want 2", id, count)
		}
	}
	walletAfter, _ := st.GetAccount(t.Context(), wallet.ID)
	shopAfter, _ := st.GetAccount(t.Context(), shop.ID)
	if walletAfter.Balance != "-20.00" || shopAfter.Balance != "20.00" {
		t.Fatalf("balances after create: %s / %s", walletAfter.Balance, shopAfter.Balance)
	}
	summary := request(t, s.Router(), http.MethodGet, "/api/v1/reports/summary", "")
	if !strings.Contains(summary.Body.String(), `"expense":"20.00"`) || !strings.Contains(summary.Body.String(), `"transaction_count":2`) {
		t.Fatalf("summary collapsed identical splits: %s", summary.Body.String())
	}

	// Updating one pair must not change the other identical pair.
	if w := request(t, s.Router(), http.MethodPut, "/api/v1/transactions/"+lines[0].ID, `{"description":"changed","tag_ids":["tag-a"]}`); w.Code != http.StatusOK {
		t.Fatalf("update pair: %d %s", w.Code, w.Body.String())
	}
	all, _ := st.ListTransactions(t.Context())
	changed, unchanged := 0, 0
	for _, line := range all {
		if line.GroupID != lines[0].GroupID {
			continue
		}
		if line.PairID == lines[0].PairID {
			if line.Description != "changed" {
				t.Fatalf("updated pair not changed: %+v", line)
			}
			changed++
		} else {
			if line.Description != "same" || len(line.TagIDs) != 0 {
				t.Fatalf("other identical split was modified: %+v", line)
			}
			unchanged++
		}
	}
	if changed != 2 || unchanged != 2 {
		t.Fatalf("changed=%d unchanged=%d, want 2/2", changed, unchanged)
	}

	// Delete reverses both identical pairs; restore reapplies both.
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/transactions/"+lines[0].ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	walletAfter, _ = st.GetAccount(t.Context(), wallet.ID)
	shopAfter, _ = st.GetAccount(t.Context(), shop.ID)
	if walletAfter.Balance != "0.00" || shopAfter.Balance != "0.00" {
		t.Fatalf("delete did not reverse both identical pairs: %s / %s", walletAfter.Balance, shopAfter.Balance)
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+lines[0].ID+"/restore", ""); w.Code != http.StatusNoContent {
		t.Fatalf("restore: %d %s", w.Code, w.Body.String())
	}
	walletAfter, _ = st.GetAccount(t.Context(), wallet.ID)
	shopAfter, _ = st.GetAccount(t.Context(), shop.ID)
	if walletAfter.Balance != "-20.00" || shopAfter.Balance != "20.00" {
		t.Fatalf("restore did not reapply both identical pairs: %s / %s", walletAfter.Balance, shopAfter.Balance)
	}
	check := request(t, s.Router(), http.MethodGet, "/api/v1/ledger/check", "")
	if !strings.Contains(check.Body.String(), `"ok":true`) {
		t.Fatalf("ledger check failed: %s", check.Body.String())
	}
}

func TestConcurrentRecurrenceRunCreatesOneOccurrence(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "bank")
	target := createTestAccount(t, st, "rent")
	rec := domain.Recurrence{
		Name: "rent", Type: domain.TxWithdrawal, SourceID: src.ID, TargetID: target.ID,
		Amount: "100.00", Currency: "CNY",
		StartDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NextDate:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		RepeatType: "monthly", RepeatEvery: 1, RemainingRepetitions: 1, Active: true,
	}
	created, err := st.CreateRecurrence(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Router()
	start := make(chan struct{})
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "/api/v1/recurrences/"+created.ID+"/run", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			codes <- w.Code
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	ok, conflict := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected status %d", code)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("concurrent runs: ok=%d conflict=%d, want 1/1", ok, conflict)
	}
	txs, err := st.ListTransactions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected one transaction group (2 lines), got %d", len(txs))
	}
	after, _ := st.GetAccount(t.Context(), src.ID)
	if after.Balance != "-100.00" {
		t.Fatalf("balance applied %s, want -100.00 (duplicate execution?)", after.Balance)
	}
	recAfter, _ := st.GetRecurrence(t.Context(), created.ID)
	if recAfter.Active {
		t.Fatalf("recurrence should be inactive after one remaining repetition: %+v", recAfter)
	}
}

func TestTOTPLoginAndSetupGuard(t *testing.T) {
	s, st := newTestServer(t)
	st.RequireAuth(true)
	h := s.Router()
	if w := request(t, h, http.MethodPost, "/api/v1/auth/register", `{"email":"totp@example.com","password":"password123"}`); w.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	login := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"totp@example.com","password":"password123"}`)
	var loginResult struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginResult); err != nil || loginResult.Token == "" {
		t.Fatalf("initial login: %s %v", login.Body.String(), err)
	}
	authed := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+loginResult.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	setup := authed(http.MethodPost, "/api/v1/auth/totp/setup", "")
	var totp struct {
		Secret string `json:"secret"`
	}
	if setup.Code != http.StatusOK || json.Unmarshal(setup.Body.Bytes(), &totp) != nil || totp.Secret == "" {
		t.Fatalf("totp setup: %d %s", setup.Code, setup.Body.String())
	}
	code := totpCodeAt(totp.Secret, time.Now().UTC())
	if w := authed(http.MethodPost, "/api/v1/auth/totp/enable", `{"code":"`+code+`"}`); w.Code != http.StatusOK {
		t.Fatalf("totp enable: %d %s", w.Code, w.Body.String())
	}
	if w := authed(http.MethodPost, "/api/v1/auth/totp/setup", ""); w.Code != http.StatusConflict {
		t.Fatalf("setup while enabled should be 409: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"totp@example.com","password":"password123"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("login without code should fail: %d %s", w.Code, w.Body.String())
	}
	// The code used to enable TOTP is already consumed and cannot be replayed.
	if w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"totp@example.com","password":"password123","code":"`+code+`"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("replayed setup code should fail: %d %s", w.Code, w.Body.String())
	}
	nextCode := totpCodeAt(totp.Secret, time.Now().UTC().Add(30*time.Second))
	if w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"totp@example.com","password":"password123","code":"`+nextCode+`"}`); w.Code != http.StatusOK {
		t.Fatalf("login with next code: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"totp@example.com","password":"password123","code":"`+nextCode+`"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("replayed login code should fail: %d %s", w.Code, w.Body.String())
	}
}

func TestConcurrentFirstRegistrationAndLastAdmin(t *testing.T) {
	s, st := newTestServer(t)
	st.RequireAuth(true)
	h := s.Router()
	start := make(chan struct{})
	results := make(chan map[string]any, 2)
	var wg sync.WaitGroup
	for _, email := range []string{"a@example.com", "b@example.com"} {
		wg.Add(1)
		go func(email string) {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"`+email+`","password":"password123"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			var out map[string]any
			if w.Code != http.StatusCreated {
				t.Errorf("register %s: %d %s", email, w.Code, w.Body.String())
				results <- nil
				return
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Errorf("decode register: %v", err)
			}
			out["_email"] = email
			results <- out
		}(email)
	}
	close(start)
	wg.Wait()
	close(results)
	adminEmail, adminID := "", ""
	userEmail, userID := "", ""
	for out := range results {
		if out == nil {
			continue
		}
		email, _ := out["_email"].(string)
		id, _ := out["id"].(string)
		switch out["role"] {
		case "admin":
			if adminEmail != "" {
				t.Fatalf("two concurrent first registrations became admin: %v", out)
			}
			adminEmail, adminID = email, id
		case "user":
			userEmail, userID = email, id
		}
	}
	if adminEmail == "" || userEmail == "" {
		t.Fatalf("expected one admin and one user, got admin=%q user=%q", adminEmail, userEmail)
	}
	login := func(email string) string {
		t.Helper()
		w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"password123"}`)
		var out struct {
			Token string `json:"token"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Token == "" {
			t.Fatalf("login %s: %d %s", email, w.Code, w.Body.String())
		}
		return out.Token
	}
	adminToken := login(adminEmail)
	userToken := login(userEmail)
	authed := func(token, method, path, body string) int {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if code := authed(adminToken, http.MethodPut, "/api/v1/users/"+userID, `{"role":"admin"}`); code != http.StatusOK {
		t.Fatalf("promote second admin: %d", code)
	}
	// Both admins concurrently try to demote themselves. At least one admin
	// must remain, so not both demotions may succeed.
	startDemote := make(chan struct{})
	demoteCodes := make(chan int, 2)
	for _, pair := range [][2]string{{adminToken, adminID}, {userToken, userID}} {
		wg.Add(1)
		go func(token, id string) {
			defer wg.Done()
			<-startDemote
			demoteCodes <- authed(token, http.MethodPut, "/api/v1/users/"+id, `{"role":"user"}`)
		}(pair[0], pair[1])
	}
	close(startDemote)
	wg.Wait()
	close(demoteCodes)
	success := 0
	for code := range demoteCodes {
		if code == http.StatusOK {
			success++
		}
	}
	if success > 1 {
		t.Fatalf("both admins were demoted concurrently (%d successes)", success)
	}
	users, err := st.ListUsers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	admins := 0
	for _, u := range users {
		if u.Role == "admin" {
			admins++
		}
	}
	if admins == 0 {
		t.Fatalf("all admins were removed: %+v", users)
	}
}

func TestDeletedTransactionIsImmutable(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")
	create := func(desc string) []domain.Transaction {
		t.Helper()
		w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions",
			`{"type":"withdrawal","source_id":"`+src.ID+`","target_id":"`+target.ID+`","amount":"5.00","currency":"CNY","description":"`+desc+`"}`)
		var lines []domain.Transaction
		if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &lines) != nil || len(lines) != 2 {
			t.Fatalf("create %s: %d %s", desc, w.Code, w.Body.String())
		}
		return lines
	}
	first := create("first")
	second := create("second")
	if w := request(t, s.Router(), http.MethodDelete, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusNotFound {
		t.Fatalf("get deleted should be 404: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodPut, "/api/v1/transactions/"+first[0].ID, `{"description":"hack"}`); w.Code != http.StatusNotFound {
		t.Fatalf("update deleted should be 404: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/reconcile", ""); w.Code != http.StatusNotFound {
		t.Fatalf("reconcile deleted should be 404: %d %s", w.Code, w.Body.String())
	}
	linkBody := `{"from_id":"` + first[0].ID + `","to_id":"` + second[0].ID + `","link_type":"related"}`
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transaction-links", linkBody); w.Code != http.StatusBadRequest {
		t.Fatalf("link to deleted should be 400: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID+"/links", ""); w.Code != http.StatusNotFound {
		t.Fatalf("links of deleted should be 404: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/restore", ""); w.Code != http.StatusNoContent {
		t.Fatalf("restore: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, s.Router(), http.MethodGet, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusOK {
		t.Fatalf("get restored should be 200: %d %s", w.Code, w.Body.String())
	}
}

func TestConcurrentBalanceAndPiggyMutations(t *testing.T) {
	s, st := newTestServer(t)
	src := createTestAccount(t, st, "wallet")
	target := createTestAccount(t, st, "shop")
	h := s.Router()
	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions",
				strings.NewReader(`{"type":"withdrawal","source_id":"`+src.ID+`","target_id":"`+target.ID+`","amount":"1.00","currency":"CNY"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Errorf("create tx: %d %s", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	srcAfter, _ := st.GetAccount(t.Context(), src.ID)
	targetAfter, _ := st.GetAccount(t.Context(), target.ID)
	if srcAfter.Balance != "-20.00" || targetAfter.Balance != "20.00" {
		t.Fatalf("lost balance updates: %s / %s", srcAfter.Balance, targetAfter.Balance)
	}

	if err := st.UpdateBalance(t.Context(), src.ID, decimal.NewFromInt(100)); err != nil {
		t.Fatal(err)
	}
	bankBody := `{"name":"goal","account_id":"` + src.ID + `","currency":"CNY"}`
	w := request(t, h, http.MethodPost, "/api/v1/piggy-banks", bankBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("create piggy: %d %s", w.Code, w.Body.String())
	}
	var bank domain.PiggyBank
	if err := json.Unmarshal(w.Body.Bytes(), &bank); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/piggy-banks/"+bank.ID+"/deposit", strings.NewReader(`{"amount":"1.00"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("piggy deposit: %d %s", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	accountAfter, _ := st.GetAccount(t.Context(), src.ID)
	banks, err := st.ListPiggyBanks(t.Context())
	if err != nil || len(banks) != 1 {
		t.Fatalf("list piggy: %v %v", banks, err)
	}
	if accountAfter.Balance != "60.00" || banks[0].CurrentAmount != "20.00" {
		t.Fatalf("piggy concurrent deposits: account=%s piggy=%s", accountAfter.Balance, banks[0].CurrentAmount)
	}
	// Withdrawing more than reserved must roll back both sides.
	over := request(t, h, http.MethodPost, "/api/v1/piggy-banks/"+bank.ID+"/withdraw", `{"amount":"50.00"}`)
	if over.Code != http.StatusBadRequest {
		t.Fatalf("over-withdraw: %d %s", over.Code, over.Body.String())
	}
	accountAfter, _ = st.GetAccount(t.Context(), src.ID)
	banks, _ = st.ListPiggyBanks(t.Context())
	if accountAfter.Balance != "60.00" || banks[0].CurrentAmount != "20.00" {
		t.Fatalf("failed withdraw mutated state: account=%s piggy=%s", accountAfter.Balance, banks[0].CurrentAmount)
	}
}

func TestBudgetRolloverBeyondOldCapAndRuleFlagUpdates(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	body := `{"name":"old daily","amount":"10.00","currency":"CNY","start_date":"2000-01-01T00:00:00Z","end_date":"2000-01-01T23:59:59Z","auto_budget_type":"reset","auto_budget_amount":"12.00","auto_budget_period":"daily"}`
	if w := request(t, h, http.MethodPost, "/api/v1/budgets", body); w.Code != http.StatusCreated {
		t.Fatalf("create budget: %d %s", w.Code, w.Body.String())
	}
	list := request(t, h, http.MethodGet, "/api/v1/budgets", "")
	var usages []budgetUsage
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &usages) != nil || len(usages) != 1 {
		t.Fatalf("list budgets: %d %s", list.Code, list.Body.String())
	}
	now := time.Now().UTC()
	if usages[0].EndDate.Before(now) || usages[0].StartDate.After(now) || usages[0].Amount != "12.00" {
		t.Fatalf("budget not rolled to current period: %+v now=%s", usages[0], now)
	}

	group := request(t, h, http.MethodPost, "/api/v1/rule-groups", `{"name":"g"}`)
	var rg domain.RuleGroup
	if group.Code != http.StatusCreated || json.Unmarshal(group.Body.Bytes(), &rg) != nil {
		t.Fatalf("create group: %d %s", group.Code, group.Body.String())
	}
	ruleBody := `{"name":"flags","rule_group_id":"` + rg.ID + `","stop_processing":true,"any_trigger":true,"triggers":[{"field":"description","operator":"contains","value":"x"}],"actions":[{"field":"description","value":"y"}]}`
	created := request(t, h, http.MethodPost, "/api/v1/rules", ruleBody)
	var rule domain.Rule
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &rule) != nil {
		t.Fatalf("create rule: %d %s", created.Code, created.Body.String())
	}
	updated := request(t, h, http.MethodPut, "/api/v1/rules/"+rule.ID, `{"stop_processing":false,"any_trigger":false,"rule_group_id":""}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("update rule flags: %d %s", updated.Code, updated.Body.String())
	}
	var after domain.Rule
	if err := json.Unmarshal(updated.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if after.StopProcessing || after.AnyTrigger || after.RuleGroupID != "" {
		t.Fatalf("rule flags not cleared: %+v", after)
	}

	// Transfer currency must match the accounts, not be ignored.
	from := createTestAccount(t, st, "from")
	to := createTestAccount(t, st, "to")
	if err := st.UpdateBalance(t.Context(), from.ID, decimal.NewFromInt(50)); err != nil {
		t.Fatal(err)
	}
	if w := request(t, h, http.MethodPost, "/api/v1/transfers", `{"from_id":"`+from.ID+`","to_id":"`+to.ID+`","amount":"10.00","currency":"USD"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("mismatched transfer currency should fail: %d %s", w.Code, w.Body.String())
	}
}

func TestAccountUpdateDeleteAndRestoreInvariants(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	wallet, err := st.CreateAccount(t.Context(), domain.Account{Name: "wallet", Type: domain.AccountAsset, Currency: "CNY", InitialBalance: "100.00", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	shop := createTestAccount(t, st, "shop")
	tx := request(t, h, http.MethodPost, "/api/v1/transactions",
		`{"type":"withdrawal","source_id":"`+wallet.ID+`","target_id":"`+shop.ID+`","amount":"20.00","currency":"CNY"}`)
	if tx.Code != http.StatusCreated {
		t.Fatalf("create tx: %d %s", tx.Code, tx.Body.String())
	}
	var lines []domain.Transaction
	if err := json.Unmarshal(tx.Body.Bytes(), &lines); err != nil || len(lines) != 2 {
		t.Fatalf("decode lines: %v %s", err, tx.Body.String())
	}

	// Editing initial balance must keep stored balance consistent with the ledger.
	update := request(t, h, http.MethodPut, "/api/v1/accounts/"+wallet.ID,
		`{"name":"wallet","type":"asset","currency":"CNY","initial_balance":"150.00","include_net_worth":true,"active":true}`)
	if update.Code != http.StatusOK {
		t.Fatalf("update account: %d %s", update.Code, update.Body.String())
	}
	var updated domain.Account
	if err := json.Unmarshal(update.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Balance != "130.00" {
		t.Fatalf("balance after initial_balance edit = %s, want 130.00", updated.Balance)
	}

	// Currency change is rejected while transactions reference the account.
	currency := request(t, h, http.MethodPut, "/api/v1/accounts/"+wallet.ID,
		`{"name":"wallet","type":"asset","currency":"USD","initial_balance":"150.00","include_net_worth":true,"active":true}`)
	if currency.Code != http.StatusBadRequest {
		t.Fatalf("currency change with transactions should fail: %d %s", currency.Code, currency.Body.String())
	}

	// Referenced accounts cannot be deleted, even after the transaction is soft-deleted.
	if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+wallet.ID, ""); w.Code != http.StatusConflict {
		t.Fatalf("delete referenced account: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/transactions/"+lines[0].ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete tx: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+wallet.ID, ""); w.Code != http.StatusConflict {
		t.Fatalf("delete account with soft-deleted tx: %d %s", w.Code, w.Body.String())
	}

	// Unused account delete and unknown restore map to 204/404.
	unused := createTestAccount(t, st, "unused")
	if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+unused.ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete unused account: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+unused.ID, ""); w.Code != http.StatusNotFound {
		t.Fatalf("delete missing account: %d %s", w.Code, w.Body.String())
	}
	if w := request(t, h, http.MethodPost, "/api/v1/transactions/does-not-exist/restore", ""); w.Code != http.StatusNotFound {
		t.Fatalf("restore missing transaction: %d %s", w.Code, w.Body.String())
	}
}

func TestReferentialCleanupOnDeletesAndRuleGroupPartialUpdate(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	wallet := createTestAccount(t, st, "wallet")
	shop := createTestAccount(t, st, "shop")

	cat := request(t, h, http.MethodPost, "/api/v1/categories", `{"name":"food"}`)
	var category domain.Category
	if cat.Code != http.StatusCreated || json.Unmarshal(cat.Body.Bytes(), &category) != nil {
		t.Fatalf("create category: %d %s", cat.Code, cat.Body.String())
	}
	tag := request(t, h, http.MethodPost, "/api/v1/tags", `{"name":"lunch"}`)
	var tagObj domain.Tag
	if tag.Code != http.StatusCreated || json.Unmarshal(tag.Body.Bytes(), &tagObj) != nil {
		t.Fatalf("create tag: %d %s", tag.Code, tag.Body.String())
	}
	budget := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"monthly","amount":"100.00","currency":"CNY"}`)
	var budgetObj domain.BudgetLimit
	if budget.Code != http.StatusCreated || json.Unmarshal(budget.Body.Bytes(), &budgetObj) != nil {
		t.Fatalf("create budget: %d %s", budget.Code, budget.Body.String())
	}
	txBody := `{"type":"withdrawal","source_id":"` + wallet.ID + `","target_id":"` + shop.ID + `","amount":"10.00","currency":"CNY","category_id":"` + category.ID + `","budget_id":"` + budgetObj.ID + `","tag_ids":["` + tagObj.ID + `"]}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", txBody); w.Code != http.StatusCreated {
		t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
	}
	for _, path := range []string{"/api/v1/categories/" + category.ID, "/api/v1/tags/" + tagObj.ID, "/api/v1/budgets/" + budgetObj.ID} {
		if w := request(t, h, http.MethodDelete, path, ""); w.Code != http.StatusNoContent {
			t.Fatalf("delete %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	txs, err := st.ListTransactions(t.Context())
	if err != nil || len(txs) == 0 {
		t.Fatalf("list transactions: %v %v", txs, err)
	}
	for _, tx := range txs {
		if tx.CategoryID != "" || tx.BudgetID != "" || len(tx.TagIDs) != 0 {
			t.Fatalf("dangling references after delete: %+v", tx)
		}
	}

	group := request(t, h, http.MethodPost, "/api/v1/rule-groups", `{"name":"g"}`)
	var rg domain.RuleGroup
	if group.Code != http.StatusCreated || json.Unmarshal(group.Body.Bytes(), &rg) != nil {
		t.Fatalf("create group: %d %s", group.Code, group.Body.String())
	}
	// Partial update must preserve active=true.
	partial := request(t, h, http.MethodPut, "/api/v1/rule-groups/"+rg.ID, `{"name":"renamed"}`)
	var updatedGroup domain.RuleGroup
	if partial.Code != http.StatusOK || json.Unmarshal(partial.Body.Bytes(), &updatedGroup) != nil || !updatedGroup.Active || updatedGroup.Name != "renamed" {
		t.Fatalf("partial group update lost active flag: %d %s", partial.Code, partial.Body.String())
	}
	rule := request(t, h, http.MethodPost, "/api/v1/rules", `{"name":"r","rule_group_id":"`+rg.ID+`","triggers":[{"field":"description","operator":"contains","value":"x"}],"actions":[{"field":"description","value":"y"}]}`)
	var ruleObj domain.Rule
	if rule.Code != http.StatusCreated || json.Unmarshal(rule.Body.Bytes(), &ruleObj) != nil {
		t.Fatalf("create rule: %d %s", rule.Code, rule.Body.String())
	}
	if w := request(t, h, http.MethodDelete, "/api/v1/rule-groups/"+rg.ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete group: %d %s", w.Code, w.Body.String())
	}
	gotRule := request(t, h, http.MethodGet, "/api/v1/rules/"+ruleObj.ID, "")
	var afterRule domain.Rule
	if gotRule.Code != http.StatusOK || json.Unmarshal(gotRule.Body.Bytes(), &afterRule) != nil || afterRule.RuleGroupID != "" {
		t.Fatalf("rule kept dangling group after group delete: %d %s", gotRule.Code, gotRule.Body.String())
	}
}

func TestWebhookDeliveryPersistsWhenRequestCanceled(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	created := request(t, h, http.MethodPost, "/api/v1/webhooks", `{"name":"hook","url":"http://127.0.0.1:1/hook"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create webhook: %d %s", created.Code, created.Body.String())
	}
	var hook domain.Webhook
	if err := json.Unmarshal(created.Body.Bytes(), &hook); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.deliverWebhook(ctx, hook, "transaction.created", map[string]string{"id": "tx-1"})
	deliveries, err := st.ListWebhookDeliveries(t.Context(), hook.ID, 10)
	if err != nil || len(deliveries) != 1 {
		t.Fatalf("delivery not persisted after canceled context: %v %v", deliveries, err)
	}
	if deliveries[0].Success || deliveries[0].Attempts != 3 {
		t.Fatalf("unexpected delivery: %+v", deliveries[0])
	}
}
