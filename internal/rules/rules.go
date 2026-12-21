package rules

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// SupportedFields lists transaction fields usable in rule triggers.
var SupportedFields = []string{
	"description", "source_id", "target_id", "type", "category_id", "budget_id",
	"notes", "external_id", "amount", "currency", "date", "cleared", "reconciled", "tag_ids",
}

// SupportedOperators lists trigger operators.
var SupportedOperators = []string{
	"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with",
	"regex", "greater_than", "less_than", "greater_or_equal", "less_or_equal",
	"before", "after", "is_empty", "is_not_empty",
}

// SupportedActionFields lists rule action fields.
var SupportedActionFields = []string{
	"category_id", "budget_id", "description", "notes", "tag_id", "add_tag",
	"remove_tag", "cleared", "reconciled", "stop_processing",
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// Normalize fills Triggers/Actions from the deprecated legacy single
// trigger/action fields (and mirrors the first entry back) and applies defaults.
func Normalize(r domain.Rule) domain.Rule {
	if len(r.Triggers) == 0 && r.Field != "" {
		r.Triggers = []domain.RuleTrigger{{Field: r.Field, Operator: r.Operator, Value: r.Value}}
	}
	if len(r.Actions) == 0 && r.ActionField != "" {
		r.Actions = []domain.RuleAction{{Field: r.ActionField, Value: r.ActionValue}}
	}
	if len(r.Triggers) > 0 && r.Field == "" {
		r.Field, r.Operator, r.Value = r.Triggers[0].Field, r.Triggers[0].Operator, r.Triggers[0].Value
	}
	if len(r.Actions) > 0 && r.ActionField == "" {
		r.ActionField, r.ActionValue = r.Actions[0].Field, r.Actions[0].Value
	}
	if r.Priority == 0 {
		r.Priority = 100
	}
	return r
}

func parseDate(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", value)
}

// Validate checks a rule's triggers and actions.
func Validate(r domain.Rule) error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	r = Normalize(r)
	if len(r.Triggers) == 0 {
		return errors.New("at least one trigger is required")
	}
	for i, trigger := range r.Triggers {
		field := strings.ToLower(strings.TrimSpace(trigger.Field))
		operator := strings.ToLower(strings.TrimSpace(trigger.Operator))
		if !contains(SupportedFields, field) {
			return fmt.Errorf("trigger %d: unsupported field %q", i+1, trigger.Field)
		}
		if !contains(SupportedOperators, operator) {
			return fmt.Errorf("trigger %d: unsupported operator %q", i+1, trigger.Operator)
		}
		switch operator {
		case "regex":
			if _, err := regexp.Compile(trigger.Value); err != nil {
				return fmt.Errorf("trigger %d: invalid regex: %w", i+1, err)
			}
		case "greater_than", "less_than", "greater_or_equal", "less_or_equal":
			if _, err := decimal.NewFromString(trigger.Value); err != nil {
				return fmt.Errorf("trigger %d: numeric operator requires a decimal value", i+1)
			}
		case "before", "after":
			if _, err := parseDate(trigger.Value); err != nil {
				return fmt.Errorf("trigger %d: date operator requires YYYY-MM-DD or RFC3339 value", i+1)
			}
		}
	}
	if len(r.Actions) == 0 {
		return errors.New("at least one action is required")
	}
	for i, action := range r.Actions {
		field := strings.ToLower(strings.TrimSpace(action.Field))
		if !contains(SupportedActionFields, field) {
			return fmt.Errorf("action %d: unsupported field %q", i+1, action.Field)
		}
		if field == "cleared" || field == "reconciled" {
			if _, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(action.Value))); err != nil {
				return fmt.Errorf("action %d: %s requires a boolean value", i+1, field)
			}
		}
	}
	return nil
}

func fieldValue(tx domain.Transaction, field string) string {
	switch strings.ToLower(field) {
	case "description":
		return tx.Description
	case "source_id":
		return tx.SourceID
	case "target_id":
		return tx.TargetID
	case "type":
		return string(tx.Type)
	case "category_id":
		return tx.CategoryID
	case "budget_id":
		return tx.BudgetID
	case "notes":
		return tx.Notes
	case "external_id":
		return tx.ExternalID
	case "amount":
		return tx.Amount.Amount.String()
	case "currency":
		return tx.Amount.Currency
	case "date":
		return tx.Date.Format(time.RFC3339)
	case "cleared":
		return strconv.FormatBool(tx.Cleared)
	case "reconciled":
		return strconv.FormatBool(tx.Reconciled)
	case "tag_ids":
		return strings.Join(tx.TagIDs, ",")
	default:
		return ""
	}
}

func matchesTrigger(trigger domain.RuleTrigger, tx domain.Transaction) bool {
	actual := fieldValue(tx, trigger.Field)
	operator := strings.ToLower(strings.TrimSpace(trigger.Operator))
	lowerActual := strings.ToLower(actual)
	lowerValue := strings.ToLower(trigger.Value)
	switch operator {
	case "equals":
		return actual == trigger.Value
	case "not_equals":
		return actual != trigger.Value
	case "contains":
		return strings.Contains(lowerActual, lowerValue)
	case "not_contains":
		return !strings.Contains(lowerActual, lowerValue)
	case "starts_with":
		return strings.HasPrefix(lowerActual, lowerValue)
	case "ends_with":
		return strings.HasSuffix(lowerActual, lowerValue)
	case "regex":
		re, err := regexp.Compile(trigger.Value)
		if err != nil {
			return false
		}
		return re.MatchString(actual)
	case "greater_than", "less_than", "greater_or_equal", "less_or_equal":
		a, errA := decimal.NewFromString(actual)
		b, errB := decimal.NewFromString(trigger.Value)
		if errA != nil || errB != nil {
			return false
		}
		switch operator {
		case "greater_than":
			return a.GreaterThan(b)
		case "less_than":
			return a.LessThan(b)
		case "greater_or_equal":
			return a.GreaterThanOrEqual(b)
		default:
			return a.LessThanOrEqual(b)
		}
	case "before", "after":
		a, errA := parseDate(actual)
		b, errB := parseDate(trigger.Value)
		if errA != nil || errB != nil {
			return false
		}
		if operator == "before" {
			return a.Before(b)
		}
		return a.After(b)
	case "is_empty":
		return strings.TrimSpace(actual) == ""
	case "is_not_empty":
		return strings.TrimSpace(actual) != ""
	default:
		return false
	}
}

func matches(rule domain.Rule, tx domain.Transaction) bool {
	if len(rule.Triggers) == 0 {
		return false
	}
	if rule.AnyTrigger {
		for _, trigger := range rule.Triggers {
			if matchesTrigger(trigger, tx) {
				return true
			}
		}
		return false
	}
	for _, trigger := range rule.Triggers {
		if !matchesTrigger(trigger, tx) {
			return false
		}
	}
	return true
}

// Apply evaluates enabled rules in priority order and mutates the transaction.
func Apply(tx domain.Transaction, ruleList []domain.Rule) domain.Transaction {
	for _, raw := range ruleList {
		rule := Normalize(raw)
		if !rule.Enabled || !matches(rule, tx) {
			continue
		}
		stop := rule.StopProcessing
		for _, action := range rule.Actions {
			switch strings.ToLower(strings.TrimSpace(action.Field)) {
			case "category_id":
				tx.CategoryID = action.Value
			case "budget_id":
				tx.BudgetID = action.Value
			case "description":
				tx.Description = action.Value
			case "notes":
				tx.Notes = action.Value
			case "tag_id", "add_tag":
				if action.Value != "" {
					tx.TagIDs = appendUnique(tx.TagIDs, action.Value)
				}
			case "remove_tag":
				tx.TagIDs = remove(tx.TagIDs, action.Value)
			case "cleared":
				if value, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(action.Value))); err == nil {
					tx.Cleared = value
				}
			case "reconciled":
				if value, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(action.Value))); err == nil {
					tx.Reconciled = value
				}
			case "stop_processing":
				stop = true
			}
		}
		if stop {
			break
		}
	}
	return tx
}

func appendUnique(values []string, value string) []string {
	for _, v := range values {
		if v == value {
			return values
		}
	}
	return append(values, value)
}

func remove(values []string, value string) []string {
	out := values[:0]
	for _, v := range values {
		if v != value {
			out = append(out, v)
		}
	}
	return out
}
