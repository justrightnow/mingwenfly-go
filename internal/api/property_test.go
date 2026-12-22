package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/shopspring/decimal"
)

func propRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func propAmount(r *rand.Rand) string {
	return decimal.NewFromInt(int64(1 + r.Intn(5000))).Shift(-2).StringFixed(2)
}

func propDecode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %T: %v body=%s", out, err, w.Body.String())
	}
	return out
}

func assertLedgerInvariant(t *testing.T, st interface {
	ListAccounts(context.Context) ([]domain.Account, error)
	ListTransactions(context.Context) ([]domain.Transaction, error)
}, step string) {
	t.Helper()
	ctx := context.Background()
	accounts, err := st.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	txs, err := st.ListTransactions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res := ledger.Check(accounts, txs); !res.OK {
		t.Fatalf("%s: ledger check failed: %+v", step, res.Issues)
	}
	expected := ledger.RecomputeBalances(accounts, txs)
	for _, a := range accounts {
		if want := expected[a.ID].StringFixed(2); a.Balance != want {
			t.Fatalf("%s: account %s balance=%s want=%s", step, a.ID, a.Balance, want)
		}
	}
	// Every movement pair is represented by exactly two journal lines sharing
	// a stable pair identity, even when splits have identical fields.
	pairCounts := map[string]int{}
	for _, tx := range txs {
		key := tx.GroupID + "\x00" + tx.PairKey()
		pairCounts[key]++
	}
	for key, count := range pairCounts {
		if count != 2 {
			t.Fatalf("%s: pair %q has %d lines, want 2", step, key, count)
		}
	}
}

// Property: every sequence of create/split/update/reconcile/delete/restore
// operations preserves the double-entry equation, unique pair identity and
// ledger consistency.
func TestPropertyLedgerLifecycleMatchesJournal(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 100)
			accounts := make([]domain.Account, 3)
			for i := range accounts {
				a, err := st.CreateAccount(ctx, domain.Account{
					Name: fmt.Sprintf("acct-%d", i), Type: domain.AccountAsset, Currency: "CNY",
					InitialBalance: propAmount(r), IncludeNetWorth: true, Active: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				accounts[i] = a
			}
			for step := 0; step < 18; step++ {
				op := r.Intn(8)
				switch op {
				case 0, 1: // single transaction
					src, dst := r.Intn(3), r.Intn(3)
					for dst == src {
						dst = r.Intn(3)
					}
					typ := "withdrawal"
					if r.Intn(2) == 0 {
						typ = "deposit"
					}
					body := fmt.Sprintf(`{"type":%q,"source_id":%q,"target_id":%q,"amount":%q,"currency":"CNY","description":"single-%d"}`,
						typ, accounts[src].ID, accounts[dst].ID, propAmount(r), step)
					if w := request(t, h, http.MethodPost, "/api/v1/transactions", body); w.Code != http.StatusCreated {
						t.Fatalf("step %d create single: %d %s", step, w.Code, w.Body.String())
					}
				case 2, 3: // split with possibly identical pairs
					src := r.Intn(3)
					splits := 2 + r.Intn(2)
					parts := make([]string, 0, splits)
					same := r.Intn(2) == 0
					for i := 0; i < splits; i++ {
						dst := r.Intn(3)
						for dst == src {
							dst = r.Intn(3)
						}
						amount := propAmount(r)
						if same {
							dst = (src + 1) % 3
							amount = "10.00"
						}
						parts = append(parts, fmt.Sprintf(`{"target_id":%q,"amount":%q,"description":"split-%d"}`, accounts[dst].ID, amount, step))
					}
					body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"currency":"CNY","splits":[%s]}`, accounts[src].ID, strings.Join(parts, ","))
					if w := request(t, h, http.MethodPost, "/api/v1/transactions", body); w.Code != http.StatusCreated {
						t.Fatalf("step %d create split: %d %s", step, w.Code, w.Body.String())
					}
				case 4: // update one pair
					txs, _ := st.ListTransactions(ctx)
					if len(txs) > 0 {
						tx := txs[r.Intn(len(txs))]
						body := fmt.Sprintf(`{"description":"updated-%d-%d"}`, step, r.Intn(1000))
						if w := request(t, h, http.MethodPut, "/api/v1/transactions/"+tx.ID, body); w.Code != http.StatusOK {
							t.Fatalf("step %d update: %d %s", step, w.Code, w.Body.String())
						}
					}
				case 5: // reconcile one pair
					txs, _ := st.ListTransactions(ctx)
					if len(txs) > 0 {
						tx := txs[r.Intn(len(txs))]
						if w := request(t, h, http.MethodPost, "/api/v1/transactions/"+tx.ID+"/reconcile", `{}`); w.Code != http.StatusOK {
							t.Fatalf("step %d reconcile: %d %s", step, w.Code, w.Body.String())
						}
					}
				case 6: // soft delete a whole group
					txs, _ := st.ListTransactions(ctx)
					if len(txs) > 0 {
						tx := txs[r.Intn(len(txs))]
						if w := request(t, h, http.MethodDelete, "/api/v1/transactions/"+tx.ID, ""); w.Code != http.StatusNoContent {
							t.Fatalf("step %d delete: %d %s", step, w.Code, w.Body.String())
						}
					}
				case 7: // restore a soft-deleted group
					deleted, _ := st.ListDeletedTransactions(ctx)
					if len(deleted) > 0 {
						tx := deleted[r.Intn(len(deleted))]
						if w := request(t, h, http.MethodPost, "/api/v1/transactions/"+tx.ID+"/restore", ""); w.Code != http.StatusNoContent {
							t.Fatalf("step %d restore: %d %s", step, w.Code, w.Body.String())
						}
					}
				}
				assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d step=%d op=%d", seed, step, op))
			}
		})
	}
}

// Property: a soft-deleted transaction is invisible to every mutation/read
// path and becomes fully readable again after restore.
func TestPropertyDeletedTransactionIsImmutable(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			h := s.Router()
			r := propRand(seed + 200)
			wallet := createTestAccount(t, st, "wallet")
			shop := createTestAccount(t, st, "shop")
			create := func(desc string) []domain.Transaction {
				body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":%q,"currency":"CNY","description":%q}`,
					wallet.ID, shop.ID, propAmount(r), desc)
				w := request(t, h, http.MethodPost, "/api/v1/transactions", body)
				if w.Code != http.StatusCreated {
					t.Fatalf("create: %d %s", w.Code, w.Body.String())
				}
				return propDecode[[]domain.Transaction](t, w)
			}
			first := create(fmt.Sprintf("first-%d", seed))
			second := create(fmt.Sprintf("second-%d", seed))
			if w := request(t, h, http.MethodDelete, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusNoContent {
				t.Fatalf("delete: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodGet, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusNotFound {
				t.Fatalf("get deleted: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodPut, "/api/v1/transactions/"+first[0].ID, `{"description":"hack"}`); w.Code != http.StatusNotFound {
				t.Fatalf("update deleted: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/reconcile", ""); w.Code != http.StatusNotFound {
				t.Fatalf("reconcile deleted: %d %s", w.Code, w.Body.String())
			}
			link := fmt.Sprintf(`{"from_id":%q,"to_id":%q,"link_type":"related"}`, first[0].ID, second[0].ID)
			if w := request(t, h, http.MethodPost, "/api/v1/transaction-links", link); w.Code != http.StatusBadRequest {
				t.Fatalf("link deleted: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodGet, "/api/v1/transactions/"+first[0].ID+"/links", ""); w.Code != http.StatusNotFound {
				t.Fatalf("links deleted: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/restore", ""); w.Code != http.StatusNoContent {
				t.Fatalf("restore: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodGet, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusOK {
				t.Fatalf("get restored: %d %s", w.Code, w.Body.String())
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d", seed))
		})
	}
}

// Property: concurrent runs of one recurrence occurrence create at most one
// transaction group, and sequential runs execute exactly the configured
// remaining repetitions.
func TestPropertyRecurrenceExecutionExactlyOnce(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 300)
			src := createTestAccount(t, st, "bank")
			dst := createTestAccount(t, st, "rent")
			start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			rec := domain.Recurrence{
				Name: fmt.Sprintf("rec-%d", seed), Type: domain.TxWithdrawal, SourceID: src.ID, TargetID: dst.ID,
				Amount: propAmount(r), Currency: "CNY",
				StartDate: start, NextDate: start, RepeatType: "monthly", RepeatEvery: 1,
				RemainingRepetitions: 1, Active: true,
			}
			created, err := st.CreateRecurrence(ctx, rec)
			if err != nil {
				t.Fatal(err)
			}
			workers := 2 + r.Intn(3)
			startCh := make(chan struct{})
			codes := make(chan int, workers)
			var wg sync.WaitGroup
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-startCh
					req := httptest.NewRequest(http.MethodPost, "/api/v1/recurrences/"+created.ID+"/run", nil)
					w := httptest.NewRecorder()
					h.ServeHTTP(w, req)
					codes <- w.Code
				}()
			}
			close(startCh)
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
			if ok != 1 || conflict != workers-1 {
				t.Fatalf("concurrent runs: ok=%d conflict=%d workers=%d", ok, conflict, workers)
			}
			txs, err := st.ListTransactions(ctx)
			if err != nil || len(txs) != 2 {
				t.Fatalf("expected one transaction group, got %d (%v)", len(txs), err)
			}
			after, _ := st.GetAccount(ctx, src.ID)
			want := decimal.RequireFromString(rec.Amount).Neg().StringFixed(2)
			if after.Balance != want {
				t.Fatalf("balance=%s want=%s", after.Balance, want)
			}
			recAfter, _ := st.GetRecurrence(ctx, created.ID)
			if recAfter.Active || recAfter.RemainingRepetitions != 0 {
				t.Fatalf("recurrence should be exhausted: %+v", recAfter)
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d recurrence", seed))
		})
	}
}

// Property: concurrent balance/piggy mutations do not lose updates, never make
// the piggy reservation negative, and preserve the account+reservation sum.
func TestPropertyConcurrentBalanceAndPiggyPreserveTotals(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 400)
			src := createTestAccount(t, st, "wallet")
			dst := createTestAccount(t, st, "shop")
			workers := 5 + r.Intn(8)
			var wg sync.WaitGroup
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":"1.00","currency":"CNY"}`, src.ID, dst.ID)
					req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions", strings.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
					w := httptest.NewRecorder()
					h.ServeHTTP(w, req)
					if w.Code != http.StatusCreated {
						t.Errorf("create tx: %d %s", w.Code, w.Body.String())
					}
				}()
			}
			wg.Wait()
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d concurrent creates", seed))
			srcAfter, _ := st.GetAccount(ctx, src.ID)
			dstAfter, _ := st.GetAccount(ctx, dst.ID)
			want := decimal.NewFromInt(int64(workers)).StringFixed(2)
			if srcAfter.Balance != "-"+want || dstAfter.Balance != want {
				t.Fatalf("lost balance updates: %s / %s", srcAfter.Balance, dstAfter.Balance)
			}

			// Fund the account and exercise concurrent piggy deposits/withdrawals.
			funding := decimal.NewFromInt(100)
			if err := st.UpdateBalance(ctx, src.ID, funding); err != nil {
				t.Fatal(err)
			}
			bankW := request(t, h, http.MethodPost, "/api/v1/piggy-banks",
				fmt.Sprintf(`{"name":"goal","account_id":%q,"currency":"CNY"}`, src.ID))
			if bankW.Code != http.StatusCreated {
				t.Fatalf("create piggy: %d %s", bankW.Code, bankW.Body.String())
			}
			bank := propDecode[domain.PiggyBank](t, bankW)
			baseAccount, _ := st.GetAccount(ctx, src.ID)
			baseSum := decimal.RequireFromString(baseAccount.Balance)
			moves := 6 + r.Intn(8)
			for i := 0; i < moves; i++ {
				wg.Add(1)
				deposit := r.Intn(2) == 0
				amount := propAmount(r)
				go func() {
					defer wg.Done()
					path := "/withdraw"
					if deposit {
						path = "/deposit"
					}
					body := fmt.Sprintf(`{"amount":%q}`, amount)
					req := httptest.NewRequest(http.MethodPost, "/api/v1/piggy-banks/"+bank.ID+path, strings.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
					w := httptest.NewRecorder()
					h.ServeHTTP(w, req)
					if w.Code != http.StatusOK && w.Code != http.StatusBadRequest {
						t.Errorf("piggy move: %d %s", w.Code, w.Body.String())
					}
				}()
			}
			wg.Wait()
			account, _ := st.GetAccount(ctx, src.ID)
			banks, err := st.ListPiggyBanks(ctx)
			if err != nil || len(banks) != 1 {
				t.Fatalf("list piggy: %v %v", banks, err)
			}
			reserved := decimal.RequireFromString(banks[0].CurrentAmount)
			if reserved.IsNegative() {
				t.Fatalf("negative reservation: %s", reserved)
			}
			sum := decimal.RequireFromString(account.Balance).Add(reserved)
			if !sum.Equal(baseSum) {
				t.Fatalf("account+piggy changed: account=%s reserved=%s base=%s", account.Balance, banks[0].CurrentAmount, baseSum)
			}
		})
	}
}

// Property: concurrent first registrations produce exactly one admin, claim
// legacy data once, and concurrent demotions never remove the last admin.
func TestPropertyAuthBootstrapAndLastAdmin(t *testing.T) {
	for seed := int64(0); seed < 4; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			st.RequireAuth(true)
			h := s.Router()
			legacyName := fmt.Sprintf("legacy-%d", seed)
			if _, err := st.CreateAccount(ctx, domain.Account{Name: legacyName, Type: domain.AccountAsset, Currency: "CNY", Active: true}); err != nil {
				t.Fatal(err)
			}
			start := make(chan struct{})
			results := make(chan map[string]any, 2)
			var wg sync.WaitGroup
			for i := 0; i < 2; i++ {
				email := fmt.Sprintf("user-%d-%d@example.com", seed, i)
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register",
						strings.NewReader(`{"email":"`+email+`","password":"password123"}`))
					req.Header.Set("Content-Type", "application/json")
					w := httptest.NewRecorder()
					h.ServeHTTP(w, req)
					if w.Code != http.StatusCreated {
						t.Errorf("register %s: %d %s", email, w.Code, w.Body.String())
						results <- nil
						return
					}
					out := propDecode[map[string]any](t, w)
					out["_email"] = email
					results <- out
				}()
			}
			close(start)
			wg.Wait()
			close(results)
			admins, users := 0, 0
			adminEmail, adminID := "", ""
			userID := ""
			for out := range results {
				if out == nil {
					continue
				}
				id, _ := out["id"].(string)
				switch out["role"] {
				case "admin":
					admins++
					adminEmail, adminID = out["_email"].(string), id
				case "user":
					users++
					userID = id
				}
			}
			if admins != 1 || users != 1 {
				t.Fatalf("concurrent first registration: admins=%d users=%d", admins, users)
			}
			login := func(email string) string {
				w := request(t, h, http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"password123"}`)
				if w.Code != http.StatusOK {
					t.Fatalf("login %s: %d %s", email, w.Code, w.Body.String())
				}
				return propDecode[struct {
					Token string `json:"token"`
				}](t, w).Token
			}
			adminToken := login(adminEmail)
			otherEmail := ""
			for i := 0; i < 2; i++ {
				candidate := fmt.Sprintf("user-%d-%d@example.com", seed, i)
				if candidate != adminEmail {
					otherEmail = candidate
				}
			}
			userToken := login(otherEmail)
			authed := func(token, method, path, body string) int {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				return w.Code
			}
			// Exactly one user (the admin) sees legacy data.
			reqA := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
			reqA.Header.Set("Authorization", "Bearer "+adminToken)
			wA := httptest.NewRecorder()
			h.ServeHTTP(wA, reqA)
			reqU := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
			reqU.Header.Set("Authorization", "Bearer "+userToken)
			wU := httptest.NewRecorder()
			h.ServeHTTP(wU, reqU)
			if !strings.Contains(wA.Body.String(), legacyName) || strings.Contains(wU.Body.String(), legacyName) {
				t.Fatalf("legacy data not claimed exactly once: admin=%s user=%s", wA.Body.String(), wU.Body.String())
			}
			if code := authed(adminToken, http.MethodPut, "/api/v1/users/"+userID, `{"role":"admin"}`); code != http.StatusOK {
				t.Fatalf("promote: %d", code)
			}
			startDemote := make(chan struct{})
			codes := make(chan int, 2)
			for _, pair := range [][2]string{{adminToken, adminID}, {userToken, userID}} {
				wg.Add(1)
				go func(token, id string) {
					defer wg.Done()
					<-startDemote
					codes <- authed(token, http.MethodPut, "/api/v1/users/"+id, `{"role":"user"}`)
				}(pair[0], pair[1])
			}
			close(startDemote)
			wg.Wait()
			close(codes)
			success := 0
			for code := range codes {
				if code == http.StatusOK {
					success++
				}
			}
			if success > 1 {
				t.Fatalf("both admins demoted concurrently (%d successes)", success)
			}
			list, err := st.ListUsers(ctx)
			if err != nil {
				t.Fatal(err)
			}
			admins = 0
			for _, u := range list {
				if u.Role == "admin" {
					admins++
				}
			}
			if admins < 1 {
				t.Fatalf("last admin removed: %+v", list)
			}
		})
	}
}

// Property: budget auto-rollover always lands on the period containing now for
// arbitrary old dates and periods, and stale rollover CAS updates are rejected.
func TestPropertyBudgetRolloverAndRuleFlags(t *testing.T) {
	periods := []string{"daily", "weekly", "monthly", "quarterly", "yearly"}
	for seed := int64(0); seed < 10; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			h := s.Router()
			r := propRand(seed + 500)
			period := periods[r.Intn(len(periods))]
			year := 2000 + r.Intn(20)
			month := 1 + r.Intn(12)
			day := 1 + r.Intn(28)
			start := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 1, 0).Add(-time.Second)
			autoAmount := propAmount(r)
			body := fmt.Sprintf(`{"name":"auto-%d","amount":"10.00","currency":"CNY","start_date":%q,"end_date":%q,"auto_budget_type":"reset","auto_budget_amount":%q,"auto_budget_period":%q}`,
				seed, start.Format(time.RFC3339), end.Format(time.RFC3339), autoAmount, period)
			w := request(t, h, http.MethodPost, "/api/v1/budgets", body)
			if w.Code != http.StatusCreated {
				t.Fatalf("create budget: %d %s", w.Code, w.Body.String())
			}
			budget := propDecode[domain.BudgetLimit](t, w)
			list := request(t, h, http.MethodGet, "/api/v1/budgets", "")
			if list.Code != http.StatusOK {
				t.Fatalf("list budgets: %d %s", list.Code, list.Body.String())
			}
			var usages []budgetUsage
			if err := json.Unmarshal(list.Body.Bytes(), &usages); err != nil || len(usages) != 1 {
				t.Fatalf("decode usages: %v %s", err, list.Body.String())
			}
			now := time.Now().UTC()
			u := usages[0]
			if u.StartDate.After(now) || u.EndDate.Before(now) || u.Amount != autoAmount {
				t.Fatalf("rolled budget not current: %+v now=%s", u, now)
			}
			// A rollover based on the stale old end date must not overwrite a newer period.
			if _, ok, err := st.AdvanceBudgetPeriod(context.Background(), budget, end); err != nil || ok {
				t.Fatalf("stale rollover CAS: ok=%v err=%v", ok, err)
			}

			// Rule flag/group updates must be able to turn true into false and clear group.
			groupW := request(t, h, http.MethodPost, "/api/v1/rule-groups", fmt.Sprintf(`{"name":"g-%d"}`, seed))
			if groupW.Code != http.StatusCreated {
				t.Fatalf("create group: %d %s", groupW.Code, groupW.Body.String())
			}
			group := propDecode[domain.RuleGroup](t, groupW)
			ruleBody := fmt.Sprintf(`{"name":"r-%d","rule_group_id":%q,"stop_processing":true,"any_trigger":true,"triggers":[{"field":"description","operator":"contains","value":"x"}],"actions":[{"field":"description","value":"y"}]}`,
				seed, group.ID)
			ruleW := request(t, h, http.MethodPost, "/api/v1/rules", ruleBody)
			if ruleW.Code != http.StatusCreated {
				t.Fatalf("create rule: %d %s", ruleW.Code, ruleW.Body.String())
			}
			rule := propDecode[domain.Rule](t, ruleW)
			updateW := request(t, h, http.MethodPut, "/api/v1/rules/"+rule.ID,
				`{"stop_processing":false,"any_trigger":false,"rule_group_id":""}`)
			if updateW.Code != http.StatusOK {
				t.Fatalf("update rule: %d %s", updateW.Code, updateW.Body.String())
			}
			updated := propDecode[domain.Rule](t, updateW)
			if updated.StopProcessing || updated.AnyTrigger || updated.RuleGroupID != "" {
				t.Fatalf("rule flags not cleared: %+v", updated)
			}
			// Partial group update preserves omitted fields.
			partialW := request(t, h, http.MethodPut, "/api/v1/rule-groups/"+group.ID, `{"name":"renamed"}`)
			if partialW.Code != http.StatusOK {
				t.Fatalf("partial group update: %d %s", partialW.Code, partialW.Body.String())
			}
			partial := propDecode[domain.RuleGroup](t, partialW)
			if !partial.Active || partial.Description != group.Description {
				t.Fatalf("partial group update lost fields: %+v", partial)
			}
		})
	}
}

// Property: deleting categories/tags/budgets/rule groups leaves no dangling
// references anywhere, and account edits/deletes preserve ledger invariants.
func TestPropertyReferentialCleanupAndAccountInvariants(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 600)
			wallet, err := st.CreateAccount(ctx, domain.Account{
				Name: "wallet", Type: domain.AccountAsset, Currency: "CNY",
				InitialBalance: propAmount(r), IncludeNetWorth: true, Active: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			shop := createTestAccount(t, st, "shop")
			catW := request(t, h, http.MethodPost, "/api/v1/categories", `{"name":"food"}`)
			tagW := request(t, h, http.MethodPost, "/api/v1/tags", `{"name":"lunch"}`)
			budgetW := request(t, h, http.MethodPost, "/api/v1/budgets", `{"name":"monthly","amount":"100.00","currency":"CNY"}`)
			groupW := request(t, h, http.MethodPost, "/api/v1/rule-groups", `{"name":"g"}`)
			if catW.Code != 201 || tagW.Code != 201 || budgetW.Code != 201 || groupW.Code != 201 {
				t.Fatalf("setup refs: %d %d %d %d", catW.Code, tagW.Code, budgetW.Code, groupW.Code)
			}
			category := propDecode[domain.Category](t, catW)
			tag := propDecode[domain.Tag](t, tagW)
			budget := propDecode[domain.BudgetLimit](t, budgetW)
			group := propDecode[domain.RuleGroup](t, groupW)
			txBody := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":%q,"currency":"CNY","category_id":%q,"budget_id":%q,"tag_ids":[%q]}`,
				wallet.ID, shop.ID, propAmount(r), category.ID, budget.ID, tag.ID)
			if w := request(t, h, http.MethodPost, "/api/v1/transactions", txBody); w.Code != 201 {
				t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
			}
			ruleW := request(t, h, http.MethodPost, "/api/v1/rules", fmt.Sprintf(`{"name":"r","rule_group_id":%q,"triggers":[{"field":"description","operator":"contains","value":"x"}],"actions":[{"field":"description","value":"y"}]}`, group.ID))
			if ruleW.Code != 201 {
				t.Fatalf("create rule: %d %s", ruleW.Code, ruleW.Body.String())
			}
			rule := propDecode[domain.Rule](t, ruleW)
			recBody := fmt.Sprintf(`{"name":"rec","type":"withdrawal","source_id":%q,"target_id":%q,"amount":"1.00","currency":"CNY","category_id":%q,"repeat_type":"monthly","repeat_every":1,"start_date":"2020-01-01","next_date":"2030-01-01","remaining_repetitions":1}`,
				wallet.ID, shop.ID, category.ID)
			if w := request(t, h, http.MethodPost, "/api/v1/recurrences", recBody); w.Code != 201 {
				t.Fatalf("create recurrence: %d %s", w.Code, w.Body.String())
			}
			for _, path := range []string{
				"/api/v1/categories/" + category.ID,
				"/api/v1/tags/" + tag.ID,
				"/api/v1/budgets/" + budget.ID,
				"/api/v1/rule-groups/" + group.ID,
			} {
				if w := request(t, h, http.MethodDelete, path, ""); w.Code != 204 {
					t.Fatalf("delete %s: %d %s", path, w.Code, w.Body.String())
				}
			}
			txs, err := st.ListTransactions(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, tx := range txs {
				if tx.CategoryID != "" || tx.BudgetID != "" || len(tx.TagIDs) != 0 {
					t.Fatalf("dangling transaction refs: %+v", tx)
				}
			}
			recs, err := st.ListRecurrences(ctx)
			if err != nil || len(recs) != 1 || recs[0].CategoryID != "" {
				t.Fatalf("dangling recurrence refs: %+v %v", recs, err)
			}
			gotRule, err := st.GetRule(ctx, rule.ID)
			if err != nil || gotRule.RuleGroupID != "" {
				t.Fatalf("dangling rule group ref: %+v %v", gotRule, err)
			}

			// Account initial_balance edits keep balance aligned; currency change
			// with transactions and deleting referenced accounts are rejected.
			newInitial := propAmount(r)
			updateW := request(t, h, http.MethodPut, "/api/v1/accounts/"+wallet.ID,
				fmt.Sprintf(`{"name":"wallet","type":"asset","currency":"CNY","initial_balance":%q,"include_net_worth":true,"active":true}`, newInitial))
			if updateW.Code != 200 {
				t.Fatalf("update account: %d %s", updateW.Code, updateW.Body.String())
			}
			updated := propDecode[domain.Account](t, updateW)
			accounts, _ := st.ListAccounts(ctx)
			txs, _ = st.ListTransactions(ctx)
			expected := ledger.RecomputeBalances(accounts, txs)
			if updated.Balance != expected[wallet.ID].StringFixed(2) {
				t.Fatalf("balance=%s want=%s", updated.Balance, expected[wallet.ID].StringFixed(2))
			}
			currencyW := request(t, h, http.MethodPut, "/api/v1/accounts/"+wallet.ID,
				fmt.Sprintf(`{"name":"wallet","type":"asset","currency":"USD","initial_balance":%q,"include_net_worth":true,"active":true}`, newInitial))
			if currencyW.Code != http.StatusBadRequest {
				t.Fatalf("currency change with tx: %d %s", currencyW.Code, currencyW.Body.String())
			}
			if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+wallet.ID, ""); w.Code != http.StatusConflict {
				t.Fatalf("delete referenced account: %d %s", w.Code, w.Body.String())
			}
			unused := createTestAccount(t, st, "unused")
			if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+unused.ID, ""); w.Code != 204 {
				t.Fatalf("delete unused account: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodDelete, "/api/v1/accounts/"+unused.ID, ""); w.Code != 404 {
				t.Fatalf("delete missing account: %d %s", w.Code, w.Body.String())
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d refs", seed))
		})
	}
}

// Property: ledger repair restores exactly the journal-derived balances and is
// idempotent, even when run concurrently with transaction creation.
func TestPropertyLedgerRepairRestoresBalances(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 700)
			accounts := make([]domain.Account, 3)
			for i := range accounts {
				a, err := st.CreateAccount(ctx, domain.Account{
					Name: fmt.Sprintf("a-%d", i), Type: domain.AccountAsset, Currency: "CNY",
					InitialBalance: propAmount(r), IncludeNetWorth: true, Active: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				accounts[i] = a
			}
			for i := 0; i < 6; i++ {
				src, dst := r.Intn(3), r.Intn(3)
				for dst == src {
					dst = r.Intn(3)
				}
				body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":%q,"currency":"CNY"}`,
					accounts[src].ID, accounts[dst].ID, propAmount(r))
				if w := request(t, h, http.MethodPost, "/api/v1/transactions", body); w.Code != 201 {
					t.Fatalf("create tx: %d %s", w.Code, w.Body.String())
				}
			}
			// Corrupt balances randomly.
			for _, a := range accounts {
				if err := st.UpdateBalance(ctx, a.ID, decimal.NewFromInt(int64(r.Intn(200)-100))); err != nil {
					t.Fatal(err)
				}
			}
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/repair", nil)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != 200 {
					t.Errorf("repair: %d %s", w.Code, w.Body.String())
				}
			}()
			go func() {
				defer wg.Done()
				body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":"1.00","currency":"CNY"}`,
					accounts[0].ID, accounts[1].ID)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != 201 {
					t.Errorf("concurrent create: %d %s", w.Code, w.Body.String())
				}
			}()
			wg.Wait()
			// A final serialized repair guarantees consistency; the second repair
			// must report no changes (idempotent).
			second := request(t, h, http.MethodPost, "/api/v1/ledger/repair", "")
			if second.Code != 200 {
				t.Fatalf("second repair: %d %s", second.Code, second.Body.String())
			}
			var result struct {
				Repaired int `json:"repaired"`
			}
			if err := json.Unmarshal(second.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Repaired != 0 {
				t.Fatalf("repair not idempotent: %s", second.Body.String())
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d repair", seed))
		})
	}
}

// Property: webhook delivery records are always persisted, bounded to at most
// three attempts, and a canceled request context never drops the record.
func TestPropertyWebhookDeliveryBoundedAndPersisted(t *testing.T) {
	for seed := int64(0); seed < 6; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 800)
			created := request(t, h, http.MethodPost, "/api/v1/webhooks",
				fmt.Sprintf(`{"name":"hook-%d","url":"http://127.0.0.1:1/hook-%d"}`, seed, seed))
			if created.Code != 201 {
				t.Fatalf("create webhook: %d %s", created.Code, created.Body.String())
			}
			hook := propDecode[domain.Webhook](t, created)
			cctx, cancel := context.WithCancel(ctx)
			cancel()
			event := fmt.Sprintf("event.%d", r.Intn(10))
			s.deliverWebhook(cctx, hook, event, map[string]any{"seed": seed, "amount": propAmount(r)})
			deliveries, err := st.ListWebhookDeliveries(ctx, hook.ID, 10)
			if err != nil || len(deliveries) != 1 {
				t.Fatalf("delivery not persisted: %v %v", deliveries, err)
			}
			d := deliveries[0]
			if d.Event != event || d.Success || d.Attempts < 1 || d.Attempts > 3 {
				t.Fatalf("unexpected delivery: %+v", d)
			}
		})
	}
}

// Property: TOTP setup guard, enable, login and replay protection hold across
// random users/secrets and consecutive time steps.
func TestPropertyTOTPSetupAndReplay(t *testing.T) {
	for seed := int64(0); seed < 4; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			st.RequireAuth(true)
			h := s.Router()
			email := fmt.Sprintf("totp-%d@example.com", seed)
			if w := request(t, h, http.MethodPost, "/api/v1/auth/register",
				`{"email":"`+email+`","password":"password123"}`); w.Code != 201 {
				t.Fatalf("register: %d %s", w.Code, w.Body.String())
			}
			login := request(t, h, http.MethodPost, "/api/v1/auth/login",
				`{"email":"`+email+`","password":"password123"}`)
			token := propDecode[struct {
				Token string `json:"token"`
			}](t, login).Token
			authed := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				return w
			}
			setup := authed(http.MethodPost, "/api/v1/auth/totp/setup", "")
			if setup.Code != 200 {
				t.Fatalf("setup: %d %s", setup.Code, setup.Body.String())
			}
			secret := propDecode[struct {
				Secret string `json:"secret"`
			}](t, setup).Secret
			now := time.Now().UTC()
			// Use a time safely inside a step and deterministic next steps.
			stepBase := now.Truncate(30 * time.Second)
			code := totpCodeAt(secret, stepBase)
			if w := authed(http.MethodPost, "/api/v1/auth/totp/enable", `{"code":"`+code+`"}`); w.Code != 200 {
				t.Fatalf("enable: %d %s", w.Code, w.Body.String())
			}
			if w := authed(http.MethodPost, "/api/v1/auth/totp/setup", ""); w.Code != http.StatusConflict {
				t.Fatalf("setup while enabled: %d %s", w.Code, w.Body.String())
			}
			loginCode := func(code string) int {
				w := request(t, h, http.MethodPost, "/api/v1/auth/login",
					`{"email":"`+email+`","password":"password123","code":"`+code+`"}`)
				return w.Code
			}
			if got := loginCode(code); got != http.StatusUnauthorized {
				t.Fatalf("replayed enable code accepted: %d", got)
			}
			next := stepBase.Add(30 * time.Second)
			nextCode := totpCodeAt(secret, next)
			if got := loginCode(nextCode); got != http.StatusOK {
				t.Fatalf("next code rejected: %d", got)
			}
			if got := loginCode(nextCode); got != http.StatusUnauthorized {
				t.Fatalf("replayed login code accepted: %d", got)
			}
		})
	}
}

// Property: CSV import counts match the row classifications, duplicates are
// skipped consistently, failed rows create no transaction, and every imported
// row retains all of its resolved tags.
func TestPropertyCSVImportAtomicRowsAndDedup(t *testing.T) {
	for seed := int64(0); seed < 6; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			h := s.Router()
			r := propRand(seed + 900)
			wallet := createTestAccount(t, st, "wallet")
			market := createTestAccount(t, st, "market")
			var buf bytes.Buffer
			cw := csv.NewWriter(&buf)
			_ = cw.Write([]string{"date", "type", "source_id", "target_id", "amount", "currency", "description", "category_id", "budget_id", "notes", "external_id", "cleared", "reconciled", "tags"})
			validUnique, duplicates, invalid := 0, 0, 0
			rowCount := 8 + r.Intn(5)
			var lastValid []string
			for i := 0; i < rowCount; i++ {
				switch {
				case i > 0 && r.Intn(5) == 0:
					_ = cw.Write(lastValid)
					duplicates++
				case r.Intn(5) == 0:
					row := []string{"2026-01-02", "withdrawal", "missing-account", market.ID, propAmount(r), "CNY",
						fmt.Sprintf("invalid-%d-%d", seed, i), "cat-x", "", "", fmt.Sprintf("ext-invalid-%d-%d", seed, i), "false", "false", "tagA,tagB"}
					_ = cw.Write(row)
					invalid++
				default:
					row := []string{"2026-01-02", "withdrawal", wallet.ID, market.ID, propAmount(r), "CNY",
						fmt.Sprintf("valid-%d-%d", seed, i), fmt.Sprintf("cat-%d-%d", seed, i), "", "",
						fmt.Sprintf("ext-%d-%d", seed, i), "false", "false", "tagA,tagB"}
					_ = cw.Write(row)
					lastValid = row
					validUnique++
				}
			}
			cw.Flush()
			body := buf.String()
			doImport := func() importSummary {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/import", strings.NewReader(body))
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != http.StatusCreated {
					t.Fatalf("import: %d %s", w.Code, w.Body.String())
				}
				return propDecode[importSummary](t, w)
			}
			summary := doImport()
			if summary.TotalRows != rowCount || summary.ImportedTransactions != validUnique ||
				summary.ImportedJournalLines != 2*validUnique || summary.SkippedDuplicates != duplicates ||
				len(summary.Errors) != invalid {
				t.Fatalf("seed=%d summary=%+v want rows=%d imported=%d dup=%d invalid=%d",
					seed, summary, rowCount, validUnique, duplicates, invalid)
			}
			txs, err := st.ListTransactions(ctx)
			if err != nil || len(txs) != 2*validUnique {
				t.Fatalf("transactions=%d want=%d err=%v", len(txs), 2*validUnique, err)
			}
			for _, tx := range txs {
				if strings.HasPrefix(tx.Description, "invalid-") {
					t.Fatalf("invalid row created transaction: %+v", tx)
				}
				if len(tx.TagIDs) != 2 {
					t.Fatalf("partial tag import: %+v", tx)
				}
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d csv", seed))
			// Re-importing the same file skips all valid rows (including prior duplicates).
			second := doImport()
			if second.ImportedTransactions != 0 || second.SkippedDuplicates != validUnique+duplicates || len(second.Errors) != invalid {
				t.Fatalf("seed=%d re-import summary=%+v", seed, second)
			}
		})
	}
}

// Property: attachment upload/list/download/delete round-trips content and
// leaves no file behind; a request without a file creates no record or file.
func TestPropertyAttachmentLifecycleCleanup(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			ctx := context.Background()
			dir := t.TempDir()
			s.WithUploadDir(dir)
			h := s.Router()
			r := propRand(seed + 1000)
			// Missing file: 400 and no leftovers.
			var empty bytes.Buffer
			mw := multipart.NewWriter(&empty)
			_ = mw.Close()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments?object_type=transaction&object_id=tx", &empty)
			req.Header.Set("Content-Type", mw.FormDataContentType())
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("missing file upload: %d %s", w.Code, w.Body.String())
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Fatalf("missing file left files: %v", entries)
			}
			filename := fmt.Sprintf("receipt-%d.txt", seed)
			content := fmt.Sprintf("content-%d-%d", seed, r.Intn(100000))
			var buf bytes.Buffer
			mw = multipart.NewWriter(&buf)
			part, err := mw.CreateFormFile("file", filename)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = part.Write([]byte(content))
			_ = mw.Close()
			req = httptest.NewRequest(http.MethodPost, "/api/v1/attachments?object_type=transaction&object_id=tx-"+fmt.Sprint(seed), &buf)
			req.Header.Set("Content-Type", mw.FormDataContentType())
			w = httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Fatalf("upload: %d %s", w.Code, w.Body.String())
			}
			a := propDecode[domain.Attachment](t, w)
			listed, err := st.ListAttachments(ctx, a.ObjectType, a.ObjectID)
			if err != nil || len(listed) != 1 || listed[0].ID != a.ID {
				t.Fatalf("list attachments: %v %v", listed, err)
			}
			download := request(t, h, http.MethodGet, "/api/v1/attachments/"+a.ID+"/download", "")
			if download.Code != http.StatusOK || download.Body.String() != content {
				t.Fatalf("download: %d %q", download.Code, download.Body.String())
			}
			del := request(t, h, http.MethodDelete, "/api/v1/attachments/"+a.ID, "")
			if del.Code != http.StatusNoContent {
				t.Fatalf("delete: %d %s", del.Code, del.Body.String())
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Fatalf("delete left files: %v", entries)
			}
			if _, _, err := st.GetAttachment(ctx, a.ID); err == nil {
				t.Fatal("attachment record still exists after delete")
			}
		})
	}
}

// Property: links whose endpoint transaction is soft-deleted are hidden from
// every read path and become visible again after restore.
func TestPropertyTransactionLinksFollowLifecycle(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			s, st := newTestServer(t)
			h := s.Router()
			r := propRand(seed + 1100)
			wallet := createTestAccount(t, st, "wallet")
			shop := createTestAccount(t, st, "shop")
			create := func(desc string) []domain.Transaction {
				body := fmt.Sprintf(`{"type":"withdrawal","source_id":%q,"target_id":%q,"amount":%q,"currency":"CNY","description":%q}`,
					wallet.ID, shop.ID, propAmount(r), desc)
				w := request(t, h, http.MethodPost, "/api/v1/transactions", body)
				if w.Code != http.StatusCreated {
					t.Fatalf("create: %d %s", w.Code, w.Body.String())
				}
				return propDecode[[]domain.Transaction](t, w)
			}
			first := create("first")
			second := create("second")
			linkW := request(t, h, http.MethodPost, "/api/v1/transaction-links",
				fmt.Sprintf(`{"from_id":%q,"to_id":%q,"link_type":"refund"}`, first[0].ID, second[0].ID))
			if linkW.Code != http.StatusCreated {
				t.Fatalf("link: %d %s", linkW.Code, linkW.Body.String())
			}
			link := propDecode[domain.TransactionLink](t, linkW)
			if w := request(t, h, http.MethodDelete, "/api/v1/transactions/"+first[0].ID, ""); w.Code != http.StatusNoContent {
				t.Fatalf("delete tx: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodGet, "/api/v1/transaction-links/"+link.ID, ""); w.Code != http.StatusNotFound {
				t.Fatalf("get hidden link: %d %s", w.Code, w.Body.String())
			}
			listed := request(t, h, http.MethodGet, "/api/v1/transaction-links?transaction_id="+first[0].ID, "")
			if listed.Code != http.StatusOK || listed.Header().Get("X-Total-Count") != "0" || !strings.Contains(listed.Body.String(), "[]") {
				t.Fatalf("list hidden link: %d %s %v", listed.Code, listed.Body.String(), listed.Header())
			}
			if w := request(t, h, http.MethodPost, "/api/v1/transactions/"+first[0].ID+"/restore", ""); w.Code != http.StatusNoContent {
				t.Fatalf("restore: %d %s", w.Code, w.Body.String())
			}
			if w := request(t, h, http.MethodGet, "/api/v1/transaction-links/"+link.ID, ""); w.Code != http.StatusOK {
				t.Fatalf("restored link: %d %s", w.Code, w.Body.String())
			}
			assertLedgerInvariant(t, st, fmt.Sprintf("seed=%d links", seed))
		})
	}
}
