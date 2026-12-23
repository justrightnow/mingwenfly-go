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
	"github.com/justrightnow/mingwenfly-go/internal/service"
)

type ruleRequest struct {
	Name           string               `json:"name"`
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
	if in.Triggers != nil {
		out.Triggers = in.Triggers
	}
	if in.Actions != nil {
		out.Actions = in.Actions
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
	return s.svc.Rules.ValidateGroup(ctx, groupID)
}

func (s *Server) activeRules(ctx context.Context) ([]domain.Rule, error) {
	return s.svc.Rules.Active(ctx)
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
		return strings.Contains(strings.ToLower(service.RuleSearchText(rule)), opts.search)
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
	result, err := s.svc.Rules.Run(r.Context(), in.RuleID, in.DryRun)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	if !in.DryRun && result.UpdatedGroups > 0 {
		s.audit(r, "rules.run", "rule", in.RuleID, "")
	}
	writeJSON(w, http.StatusOK, result)
}
