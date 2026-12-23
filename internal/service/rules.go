package service

import (
	"context"
	"errors"
	"strings"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
)

// RuleService owns rule validation, activation and batch execution.
type RuleService struct{ *Service }

// Active returns enabled rules, excluding those in inactive rule groups.
func (s RuleService) Active(ctx context.Context) ([]domain.Rule, error) {
	ruleList, err := s.Store.ListRules(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := s.Store.ListRuleGroups(ctx)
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

// ValidateGroup verifies that a rule group exists when provided.
func (s RuleService) ValidateGroup(ctx context.Context, groupID string) error {
	if groupID == "" {
		return nil
	}
	groups, err := s.Store.ListRuleGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g.ID == groupID {
			return nil
		}
	}
	return Validation(errors.New("rule_group_id does not exist"))
}

// RuleChange describes one group changed by a rule run.
type RuleChange struct {
	GroupID    string   `json:"group_id"`
	Before     string   `json:"before_description"`
	After      string   `json:"after_description"`
	CategoryID string   `json:"category_id"`
	BudgetID   string   `json:"budget_id"`
	TagIDs     []string `json:"tag_ids,omitempty"`
	Cleared    bool     `json:"cleared"`
	Reconciled bool     `json:"reconciled"`
}

// RuleRunResult summarizes a dry-run or applied batch rule execution.
type RuleRunResult struct {
	DryRun        bool         `json:"dry_run"`
	MatchedGroups int          `json:"matched_groups"`
	UpdatedGroups int          `json:"updated_groups"`
	UpdatedLines  int          `json:"updated_lines"`
	Changes       []RuleChange `json:"changes"`
}

// Run executes rules against transactions, optionally in dry-run mode.
func (s RuleService) Run(ctx context.Context, ruleID string, dryRun bool) (RuleRunResult, error) {
	var ruleList []domain.Rule
	if ruleID != "" {
		rule, err := s.Store.GetRule(ctx, ruleID)
		if err != nil {
			return RuleRunResult{}, NotFound(err)
		}
		ruleList = []domain.Rule{rules.Normalize(rule)}
	} else {
		var err error
		ruleList, err = s.Active(ctx)
		if err != nil {
			return RuleRunResult{}, Internal(err)
		}
	}
	txs, err := s.Store.ListTransactions(ctx)
	if err != nil {
		return RuleRunResult{}, Internal(err)
	}
	groups := make(map[string][]domain.Transaction)
	order := make([]string, 0)
	for _, tx := range txs {
		key := tx.PairID
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], tx)
	}
	changes := make([]RuleChange, 0)
	updatedGroups := 0
	updatedLines := 0
	for _, key := range order {
		lines := groups[key]
		primary := lines[0]
		updated := rules.Apply(primary, ruleList)
		if !rules.Changed(primary, updated) {
			continue
		}
		changes = append(changes, RuleChange{
			GroupID: primary.GroupID, Before: primary.Description, After: updated.Description,
			CategoryID: updated.CategoryID, BudgetID: updated.BudgetID, TagIDs: updated.TagIDs,
			Cleared: updated.Cleared, Reconciled: updated.Reconciled,
		})
		if dryRun {
			continue
		}
		changedLines := make([]domain.Transaction, 0, len(lines))
		for _, line := range lines {
			line.Description = updated.Description
			line.CategoryID = updated.CategoryID
			line.BudgetID = updated.BudgetID
			line.Notes = updated.Notes
			line.Cleared = updated.Cleared
			line.Reconciled = updated.Reconciled
			line.TagIDs = append([]string(nil), updated.TagIDs...)
			changedLines = append(changedLines, line)
		}
		if err := s.Store.UpdateTransactionLines(ctx, changedLines, true); err != nil {
			return RuleRunResult{}, Internal(err)
		}
		updatedLines += len(changedLines)
		updatedGroups++
	}
	return RuleRunResult{
		DryRun: dryRun, MatchedGroups: len(changes), UpdatedGroups: updatedGroups,
		UpdatedLines: updatedLines, Changes: changes,
	}, nil
}

// RuleSearchText returns searchable text for a rule.
func RuleSearchText(rule domain.Rule) string {
	var b strings.Builder
	b.WriteString(rule.Name)
	for _, trigger := range rule.Triggers {
		b.WriteString(" " + trigger.Field + " " + trigger.Value)
	}
	for _, action := range rule.Actions {
		b.WriteString(" " + action.Field + " " + action.Value)
	}
	return b.String()
}
