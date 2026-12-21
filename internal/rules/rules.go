package rules

import (
	"strings"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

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
	default:
		return ""
	}
}

func matches(rule domain.Rule, tx domain.Transaction) bool {
	actual := fieldValue(tx, rule.Field)
	switch strings.ToLower(rule.Operator) {
	case "equals":
		return actual == rule.Value
	case "contains":
		return strings.Contains(strings.ToLower(actual), strings.ToLower(rule.Value))
	case "starts_with":
		return strings.HasPrefix(strings.ToLower(actual), strings.ToLower(rule.Value))
	default:
		return false
	}
}

// Apply evaluates enabled rules in priority order and mutates the transaction.
func Apply(tx domain.Transaction, rules []domain.Rule) domain.Transaction {
	for _, rule := range rules {
		if !rule.Enabled || !matches(rule, tx) {
			continue
		}
		switch strings.ToLower(rule.ActionField) {
		case "category_id":
			tx.CategoryID = rule.ActionValue
		case "description":
			tx.Description = rule.ActionValue
		case "budget_id":
			tx.BudgetID = rule.ActionValue
		case "tag_id":
			if rule.ActionValue != "" {
				tx.TagIDs = appendUnique(tx.TagIDs, rule.ActionValue)
			}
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
