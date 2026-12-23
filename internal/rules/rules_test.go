package rules

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func testTx() domain.Transaction {
	return domain.Transaction{
		ID: "tx1", Type: domain.TxWithdrawal, Description: "Coffee Shop",
		Amount: domain.Money{Amount: decimal.RequireFromString("12.50"), Currency: "CNY"},
		Date:   time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC),
		Notes:  "morning latte", TagIDs: []string{"old-tag"},
	}
}

func TestApplyMultiTriggerAndActions(t *testing.T) {
	rule := domain.Rule{
		Name:    "coffee rule",
		Enabled: true,
		Triggers: []domain.RuleTrigger{
			{Field: "description", Operator: "contains", Value: "coffee"},
			{Field: "amount", Operator: "greater_than", Value: "10"},
		},
		Actions: []domain.RuleAction{
			{Field: "category_id", Value: "cat-coffee"},
			{Field: "add_tag", Value: "food"},
			{Field: "remove_tag", Value: "old-tag"},
			{Field: "notes", Value: "rule applied"},
		},
	}
	out := Apply(testTx(), []domain.Rule{rule})
	if out.CategoryID != "cat-coffee" || out.Notes != "rule applied" {
		t.Fatalf("unexpected fields: %+v", out)
	}
	if len(out.TagIDs) != 1 || out.TagIDs[0] != "food" {
		t.Fatalf("unexpected tags: %v", out.TagIDs)
	}

	// AND semantics: second trigger fails when amount is too high.
	rule.Triggers[1].Value = "100"
	out = Apply(testTx(), []domain.Rule{rule})
	if out.CategoryID != "" {
		t.Fatalf("rule should not match: %+v", out)
	}

	// OR semantics via AnyTrigger.
	rule.AnyTrigger = true
	out = Apply(testTx(), []domain.Rule{rule})
	if out.CategoryID != "cat-coffee" {
		t.Fatalf("AnyTrigger should match: %+v", out)
	}
}

func TestApplyOperatorsAndStopProcessing(t *testing.T) {
	tx := testTx()
	cases := []domain.RuleTrigger{
		{Field: "description", Operator: "ends_with", Value: "shop"},
		{Field: "description", Operator: "not_contains", Value: "tea"},
		{Field: "description", Operator: "regex", Value: `(?i)^coffee`},
		{Field: "amount", Operator: "less_than", Value: "20"},
		{Field: "date", Operator: "after", Value: "2026-03-01"},
		{Field: "date", Operator: "before", Value: "2026-04-01"},
		{Field: "notes", Operator: "is_not_empty"},
		{Field: "category_id", Operator: "is_empty"},
	}
	for _, trigger := range cases {
		rule := domain.Rule{
			Name: "r", Enabled: true,
			Triggers: []domain.RuleTrigger{trigger},
			Actions:  []domain.RuleAction{{Field: "category_id", Value: "hit"}},
		}
		if got := Apply(tx, []domain.Rule{rule}); got.CategoryID != "hit" {
			t.Fatalf("trigger %+v did not match", trigger)
		}
	}

	stop := domain.Rule{
		Name: "stop", Enabled: true, Priority: 1,
		Triggers:       []domain.RuleTrigger{{Field: "description", Operator: "contains", Value: "coffee"}},
		Actions:        []domain.RuleAction{{Field: "description", Value: "rewritten"}},
		StopProcessing: true,
	}
	later := domain.Rule{
		Name: "later", Enabled: true, Priority: 2,
		Triggers: []domain.RuleTrigger{{Field: "description", Operator: "equals", Value: "Coffee Shop"}},
		Actions:  []domain.RuleAction{{Field: "category_id", Value: "should-not-run"}},
	}
	out := Apply(tx, []domain.Rule{stop, later})
	if out.Description != "rewritten" || out.CategoryID != "" {
		t.Fatalf("stop processing failed: %+v", out)
	}
}

func TestValidate(t *testing.T) {
	valid := domain.Rule{
		Name: "ok", Enabled: true,
		Triggers: []domain.RuleTrigger{{Field: "description", Operator: "contains", Value: "x"}},
		Actions:  []domain.RuleAction{{Field: "category_id", Value: "c"}},
	}
	if err := Validate(valid); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}
	badOperator := valid
	badOperator.Triggers = []domain.RuleTrigger{{Field: "description", Operator: "sounds_like", Value: "x"}}
	if err := Validate(badOperator); err == nil {
		t.Fatal("expected unsupported operator error")
	}
	badRegex := valid
	badRegex.Triggers = []domain.RuleTrigger{{Field: "description", Operator: "regex", Value: "["}}
	if err := Validate(badRegex); err == nil {
		t.Fatal("expected invalid regex error")
	}
	badAction := valid
	badAction.Actions = []domain.RuleAction{{Field: "balance", Value: "c"}}
	if err := Validate(badAction); err == nil {
		t.Fatal("expected unsupported action error")
	}
}
