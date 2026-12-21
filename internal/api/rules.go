package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
)

type ruleRequest struct {
	Name           string               `json:"name"`
	Field          string               `json:"field"`
	Operator       string               `json:"operator"`
	Value          string               `json:"value"`
	ActionField    string               `json:"action_field"`
	ActionValue    string               `json:"action_value"`
	Enabled        *bool                `json:"enabled"`
	Priority       int                  `json:"priority"`
	RuleGroupID    *string              `json:"rule_group_id"`
	StopProcessing *bool                `json:"stop_processing"`
	AnyTrigger     *bool                `json:"any_trigger"`
	Triggers       []domain.RuleTrigger `json:"triggers"`
	Actions        []domain.RuleAction  `json:"actions"`
}

func (in ruleRequest) toRule(base domain.Rule) domain.Rule {
	out := base
	if in.Name != "" {
		out.Name = strings.TrimSpace(in.Name)
	}
	if len(in.Triggers) > 0 {
		// Triggers/Actions are authoritative when provided; legacy fields are
		// only accepted for compatibility and are mirrored by Normalize.
		out.Triggers = in.Triggers
		out.Field, out.Operator, out.Value = "", "", ""
	} else if in.Field != "" || in.Operator != "" || in.Value != "" {
		trigger := domain.RuleTrigger{Field: in.Field, Operator: in.Operator, Value: in.Value}
		if trigger.Field == "" {
			trigger.Field = out.Field
		}
		if trigger.Operator == "" {
			trigger.Operator = out.Operator
		}
		if trigger.Value == "" {
			trigger.Value = out.Value
		}
		out.Triggers = []domain.RuleTrigger{trigger}
		out.Field, out.Operator, out.Value = "", "", ""
	}
	if len(in.Actions) > 0 {
		out.Actions = in.Actions
		out.ActionField, out.ActionValue = "", ""
	} else if in.ActionField != "" || in.ActionValue != "" {
		action := domain.RuleAction{Field: in.ActionField, Value: in.ActionValue}
		if action.Field == "" {
			action.Field = out.ActionField
		}
		if action.Value == "" {
			action.Value = out.ActionValue
		}
		out.Actions = []domain.RuleAction{action}
		out.ActionField, out.ActionValue = "", ""
	}
	if in.Enabled != nil {
		out.Enabled = *in.Enabled
	}
	if in.Priority != 0 {
		out.Priority = in.Priority
	}
	if in.RuleGroupID != nil {
		out.RuleGroupID = strings.TrimSpace(*in.RuleGroupID)
	}
	if in.StopProcessing != nil {
		out.StopProcessing = *in.StopProcessing
	}
	if in.AnyTrigger != nil {
		out.AnyTrigger = *in.AnyTrigger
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
	s.audit(r, "rule.updated", "rule", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteRule(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "rule.deleted", "rule", id, "")
	w.WriteHeader(http.StatusNoContent)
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
	s.audit(r, "rule_group.created", "rule_group", out.ID, out.Name)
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
	id := chi.URLParam(r, "id")
	current, err := s.store.GetRuleGroup(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Active      *bool   `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	current.Name = in.Name
	if in.Description != nil {
		current.Description = *in.Description
	}
	if in.Active != nil {
		current.Active = *in.Active
	}
	out, err := s.store.UpdateRuleGroup(r.Context(), current)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "rule_group.updated", "rule_group", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRuleGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteRuleGroup(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "rule_group.deleted", "rule_group", id, "")
	w.WriteHeader(http.StatusNoContent)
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
	s.audit(r, "rule.created", "rule", out.ID, out.Name)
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
		changedLines := make([]domain.Transaction, 0, len(lines))
		for _, line := range lines {
			line.Description = updated.Description
			line.CategoryID = updated.CategoryID
			line.BudgetID = updated.BudgetID
			line.Notes = updated.Notes
			line.Cleared = updated.Cleared
			line.TagIDs = append([]string(nil), updated.TagIDs...)
			changedLines = append(changedLines, line)
		}
		if err := s.store.UpdateTransactionLines(r.Context(), changedLines, true); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		updatedLines += len(changedLines)
		updatedGroups++
	}
	if !in.DryRun && updatedGroups > 0 {
		s.audit(r, "rules.run", "rule", in.RuleID, "")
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
