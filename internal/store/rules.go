package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func ruleJSON(r domain.Rule) (triggers, actions string) {
	if len(r.Triggers) > 0 {
		if raw, err := json.Marshal(r.Triggers); err == nil {
			triggers = string(raw)
		}
	}
	if len(r.Actions) > 0 {
		if raw, err := json.Marshal(r.Actions); err == nil {
			actions = string(raw)
		}
	}
	return triggers, actions
}

func decodeRuleJSON(r *domain.Rule, triggers, actions string) {
	if triggers != "" {
		_ = json.Unmarshal([]byte(triggers), &r.Triggers)
	}
	if actions != "" {
		_ = json.Unmarshal([]byte(actions), &r.Actions)
	}
}

func (s *Store) CreateRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.Priority == 0 {
		r.Priority = 100
	}
	triggers, actions := ruleJSON(r)
	err := s.exec(ctx, `INSERT INTO rules(id,owner_id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, s.owner(ctx), r.Name, r.Field, r.Operator, r.Value, r.ActionField, r.ActionValue, r.Enabled, r.Priority,
		nullString(r.RuleGroupID), r.StopProcessing, r.AnyTrigger, triggers, actions)
	return r, err
}

func (s *Store) GetRule(ctx context.Context, id string) (domain.Rule, error) {
	row := s.queryRow(ctx, `SELECT id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json FROM rules WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var r domain.Rule
	var enabled, stop, any int
	var group sql.NullString
	var triggers, actions string
	if err := row.Scan(&r.ID, &r.Name, &r.Field, &r.Operator, &r.Value, &r.ActionField, &r.ActionValue, &enabled, &r.Priority, &group, &stop, &any, &triggers, &actions); err != nil {
		return domain.Rule{}, err
	}
	r.Enabled = enabled != 0
	r.StopProcessing = stop != 0
	r.AnyTrigger = any != 0
	r.RuleGroupID = group.String
	decodeRuleJSON(&r, triggers, actions)
	return r, nil
}

func (s *Store) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := s.query(ctx, `SELECT id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json FROM rules WHERE owner_id=? ORDER BY priority,id`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Rule
	for rows.Next() {
		var r domain.Rule
		var enabled, stop, any int
		var group sql.NullString
		var triggers, actions string
		if err := rows.Scan(&r.ID, &r.Name, &r.Field, &r.Operator, &r.Value, &r.ActionField, &r.ActionValue, &enabled, &r.Priority, &group, &stop, &any, &triggers, &actions); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		r.StopProcessing = stop != 0
		r.AnyTrigger = any != 0
		r.RuleGroupID = group.String
		decodeRuleJSON(&r, triggers, actions)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	if r.Priority == 0 {
		r.Priority = 100
	}
	triggers, actions := ruleJSON(r)
	err := s.exec(ctx, `UPDATE rules SET name=?,field=?,operator=?,value=?,action_field=?,action_value=?,enabled=?,priority=?,rule_group_id=?,stop_processing=?,any_trigger=?,triggers_json=?,actions_json=? WHERE id=? AND owner_id=?`,
		r.Name, r.Field, r.Operator, r.Value, r.ActionField, r.ActionValue, r.Enabled, r.Priority,
		nullString(r.RuleGroupID), r.StopProcessing, r.AnyTrigger, triggers, actions, r.ID, s.owner(ctx))
	return r, err
}

func (s *Store) DeleteRule(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM rules WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) CreateRuleGroup(ctx context.Context, g domain.RuleGroup) (domain.RuleGroup, error) {
	if g.ID == "" {
		g.ID = uuid.NewString()
	}
	err := s.exec(ctx, `INSERT INTO rule_groups(id,owner_id,name,description,active) VALUES (?,?,?,?,?)`, g.ID, s.owner(ctx), g.Name, g.Description, g.Active)
	return g, err
}

func (s *Store) UpdateRuleGroup(ctx context.Context, g domain.RuleGroup) (domain.RuleGroup, error) {
	err := s.exec(ctx, `UPDATE rule_groups SET name=?,description=?,active=? WHERE id=? AND owner_id=?`, g.Name, g.Description, g.Active, g.ID, s.owner(ctx))
	return g, err
}

func (s *Store) GetRuleGroup(ctx context.Context, id string) (domain.RuleGroup, error) {
	var g domain.RuleGroup
	var active int
	err := s.queryRow(ctx, `SELECT id,name,description,active FROM rule_groups WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(&g.ID, &g.Name, &g.Description, &active)
	g.Active = active != 0
	return g, err
}

func (s *Store) DeleteRuleGroup(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.exec(ctx, `UPDATE rules SET rule_group_id=NULL WHERE owner_id=? AND rule_group_id=?`, s.owner(ctx), id); err != nil {
			return err
		}
		return tx.exec(ctx, `DELETE FROM rule_groups WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	})
}

func (s *Store) ListRuleGroups(ctx context.Context) ([]domain.RuleGroup, error) {
	rows, err := s.query(ctx, `SELECT id,name,description,active FROM rule_groups WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RuleGroup
	for rows.Next() {
		var g domain.RuleGroup
		var active int
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &active); err != nil {
			return nil, err
		}
		g.Active = active != 0
		out = append(out, g)
	}
	return out, rows.Err()
}
