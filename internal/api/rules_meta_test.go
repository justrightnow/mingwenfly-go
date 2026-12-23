package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func TestRuleMetadataExposesCanonicalFields(t *testing.T) {
	s, _ := newTestServer(t)
	w := request(t, s.Router(), http.MethodGet, "/api/v1/meta/rules", "")
	if w.Code != http.StatusOK {
		t.Fatalf("meta rules: %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`"key":"reconciled"`, `"key":"tag_ids"`, `"key":"contains"`, `"key":"stop_processing"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("meta rules missing %s: %s", want, body)
		}
	}
}

func TestRunRulesPersistsReconciledAction(t *testing.T) {
	s, st := newTestServer(t)
	h := s.Router()
	src := createTestAccount(t, st, "wallet")
	expense := createTestAccount(t, st, "shop")

	pre := `{"type":"withdrawal","source_id":"` + src.ID + `","target_id":"` + expense.ID + `","amount":"9.50","currency":"CNY","description":"subscription","date":"2026-03-05T00:00:00Z"}`
	if w := request(t, h, http.MethodPost, "/api/v1/transactions", pre); w.Code != http.StatusCreated {
		t.Fatalf("pre tx: %d %s", w.Code, w.Body.String())
	}
	ruleBody := `{"name":"reconcile subscriptions","triggers":[{"field":"description","operator":"contains","value":"subscription"}],"actions":[{"field":"reconciled","value":"true"}]}`
	created := request(t, h, http.MethodPost, "/api/v1/rules", ruleBody)
	if created.Code != http.StatusCreated {
		t.Fatalf("create rule: %d %s", created.Code, created.Body.String())
	}
	var rule domain.Rule
	if err := json.Unmarshal(created.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}

	dry := request(t, h, http.MethodPost, "/api/v1/rules/run?dry_run=true", `{"rule_id":"`+rule.ID+`"}`)
	if dry.Code != http.StatusOK || !strings.Contains(dry.Body.String(), `"reconciled":true`) {
		t.Fatalf("dry run should report reconciled change: %d %s", dry.Code, dry.Body.String())
	}
	run := request(t, h, http.MethodPost, "/api/v1/rules/run", `{"rule_id":"`+rule.ID+`"}`)
	if run.Code != http.StatusOK || !strings.Contains(run.Body.String(), `"updated_groups":1`) {
		t.Fatalf("run rules: %d %s", run.Code, run.Body.String())
	}
	txs, err := st.ListTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range txs {
		if !tx.Reconciled {
			t.Fatalf("reconciled action not persisted: %+v", tx)
		}
	}
}
