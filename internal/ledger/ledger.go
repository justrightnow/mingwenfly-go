// Package ledger implements double-entry consistency checks for the store.
package ledger

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// Issue describes one consistency problem found in the ledger.
type Issue struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	GroupID       string `json:"group_id,omitempty"`
	TransactionID string `json:"transaction_id,omitempty"`
	AccountID     string `json:"account_id,omitempty"`
	Expected      string `json:"expected,omitempty"`
	Actual        string `json:"actual,omitempty"`
}

// Result is the outcome of a ledger consistency check.
type Result struct {
	OK                  bool      `json:"ok"`
	Issues              []Issue   `json:"issues"`
	CheckedAt           time.Time `json:"checked_at"`
	CheckedAccounts     int       `json:"checked_accounts"`
	CheckedTransactions int       `json:"checked_transactions"`
	CheckedGroups       int       `json:"checked_groups"`
}

// ValidateMovement validates a single transaction movement before it is stored.
func ValidateMovement(typ domain.TransactionType, source, target domain.Account, amount decimal.Decimal, currency string) error {
	if !typ.Valid() {
		return fmt.Errorf("invalid transaction type")
	}
	if !amount.IsPositive() {
		return fmt.Errorf("amount must be a positive decimal")
	}
	if source.ID == "" || target.ID == "" {
		return fmt.Errorf("source and target accounts are required")
	}
	if source.ID == target.ID {
		return fmt.Errorf("source and target accounts must be different")
	}
	if currency == "" {
		return fmt.Errorf("currency is required")
	}
	if source.Currency != currency || target.Currency != currency {
		return fmt.Errorf("transaction currency must match both accounts")
	}
	return nil
}

// Deltas returns the balance change for source and target accounts of one
// movement. Withdrawal, transfer and reconciliation move money from source to
// target; deposit and opening balance store the receiving account as source.
func Deltas(typ domain.TransactionType, amount decimal.Decimal) (sourceDelta, targetDelta decimal.Decimal, ok bool) {
	switch typ {
	case domain.TxWithdrawal, domain.TxTransfer, domain.TxReconciliation:
		return amount.Neg(), amount, true
	case domain.TxDeposit, domain.TxOpening:
		return amount, amount.Neg(), true
	default:
		return decimal.Zero, decimal.Zero, false
	}
}

// Check verifies that stored account balances match the movements recorded in
// transactions and that every transaction group is internally consistent.
func Check(accounts []domain.Account, txs []domain.Transaction) Result {
	res := Result{
		OK:                  true,
		Issues:              make([]Issue, 0),
		CheckedAt:           time.Now().UTC(),
		CheckedAccounts:     len(accounts),
		CheckedTransactions: len(txs),
	}
	add := func(issue Issue) {
		res.Issues = append(res.Issues, issue)
	}

	accountByID := make(map[string]domain.Account, len(accounts))
	expected := make(map[string]decimal.Decimal, len(accounts))
	for _, account := range accounts {
		accountByID[account.ID] = account
		initial, err := decimal.NewFromString(account.InitialBalance)
		if err != nil {
			add(Issue{
				Code:      "invalid_initial_balance",
				Message:   fmt.Sprintf("account %q has an invalid initial balance %q", account.Name, account.InitialBalance),
				AccountID: account.ID,
			})
			initial = decimal.Zero
		}
		expected[account.ID] = initial
		if _, err := decimal.NewFromString(account.Balance); err != nil {
			add(Issue{
				Code:      "invalid_balance",
				Message:   fmt.Sprintf("account %q has an invalid balance %q", account.Name, account.Balance),
				AccountID: account.ID,
			})
		}
	}

	groups := make(map[string][]domain.Transaction)
	order := make([]string, 0)
	for _, tx := range txs {
		if _, exists := groups[tx.GroupID]; !exists {
			order = append(order, tx.GroupID)
		}
		groups[tx.GroupID] = append(groups[tx.GroupID], tx)
	}
	res.CheckedGroups = len(order)

	for _, groupID := range order {
		lines := groups[groupID]
		first := lines[0]
		groupIssue := false

		if len(lines) < 2 {
			add(Issue{
				Code:          "incomplete_group",
				Message:       fmt.Sprintf("transaction group %s has %d journal line(s), expected at least 2", groupID, len(lines)),
				GroupID:       groupID,
				TransactionID: first.ID,
			})
			groupIssue = true
		} else if len(lines)%2 != 0 {
			add(Issue{
				Code:          "unbalanced_group",
				Message:       fmt.Sprintf("transaction group %s has an odd number of journal lines (%d)", groupID, len(lines)),
				GroupID:       groupID,
				TransactionID: first.ID,
			})
			groupIssue = true
		}

		for _, line := range lines[1:] {
			if line.Type != first.Type || line.SourceID != first.SourceID ||
				line.TargetID != first.TargetID || line.Amount.Currency != first.Amount.Currency ||
				!line.Amount.Amount.Equal(first.Amount.Amount) {
				add(Issue{
					Code:          "inconsistent_group",
					Message:       fmt.Sprintf("transaction group %s contains mismatched journal lines", groupID),
					GroupID:       groupID,
					TransactionID: line.ID,
				})
				groupIssue = true
				break
			}
		}

		source, sourceOK := accountByID[first.SourceID]
		target, targetOK := accountByID[first.TargetID]
		if !sourceOK {
			add(Issue{
				Code:          "missing_account",
				Message:       fmt.Sprintf("transaction %s references missing source account %s", first.ID, first.SourceID),
				GroupID:       groupID,
				TransactionID: first.ID,
				AccountID:     first.SourceID,
			})
			groupIssue = true
		}
		if !targetOK {
			add(Issue{
				Code:          "missing_account",
				Message:       fmt.Sprintf("transaction %s references missing target account %s", first.ID, first.TargetID),
				GroupID:       groupID,
				TransactionID: first.ID,
				AccountID:     first.TargetID,
			})
			groupIssue = true
		}
		if !first.Amount.Amount.IsPositive() {
			add(Issue{
				Code:          "invalid_amount",
				Message:       fmt.Sprintf("transaction %s has non-positive amount %s", first.ID, first.Amount.Amount.String()),
				GroupID:       groupID,
				TransactionID: first.ID,
			})
			groupIssue = true
		}
		if first.SourceID == first.TargetID {
			add(Issue{
				Code:          "self_transfer",
				Message:       fmt.Sprintf("transaction %s uses the same account as source and target", first.ID),
				GroupID:       groupID,
				TransactionID: first.ID,
				AccountID:     first.SourceID,
			})
			groupIssue = true
		}
		if sourceOK && first.Amount.Currency != source.Currency {
			add(Issue{
				Code:          "currency_mismatch",
				Message:       fmt.Sprintf("transaction %s currency %s does not match source account currency %s", first.ID, first.Amount.Currency, source.Currency),
				GroupID:       groupID,
				TransactionID: first.ID,
				AccountID:     source.ID,
			})
			groupIssue = true
		}
		if targetOK && first.Amount.Currency != target.Currency {
			add(Issue{
				Code:          "currency_mismatch",
				Message:       fmt.Sprintf("transaction %s currency %s does not match target account currency %s", first.ID, first.Amount.Currency, target.Currency),
				GroupID:       groupID,
				TransactionID: first.ID,
				AccountID:     target.ID,
			})
			groupIssue = true
		}

		sourceDelta, targetDelta, validType := Deltas(first.Type, first.Amount.Amount)
		if !validType {
			add(Issue{
				Code:          "invalid_type",
				Message:       fmt.Sprintf("transaction %s has invalid type %q", first.ID, first.Type),
				GroupID:       groupID,
				TransactionID: first.ID,
			})
			groupIssue = true
		} else if !sourceDelta.Add(targetDelta).IsZero() {
			add(Issue{
				Code:          "unbalanced_group",
				Message:       fmt.Sprintf("transaction group %s does not balance to zero", groupID),
				GroupID:       groupID,
				TransactionID: first.ID,
			})
			groupIssue = true
		}

		// Only apply a group's movement once: the two journal lines are
		// mirrored records of the same movement.
		if !groupIssue && sourceOK && targetOK && validType {
			expected[first.SourceID] = expected[first.SourceID].Add(sourceDelta)
			expected[first.TargetID] = expected[first.TargetID].Add(targetDelta)
		}
	}

	for _, account := range accounts {
		actual, err := decimal.NewFromString(account.Balance)
		if err != nil {
			continue
		}
		want, ok := expected[account.ID]
		if !ok {
			continue
		}
		if !want.Equal(actual) {
			add(Issue{
				Code:      "balance_mismatch",
				Message:   fmt.Sprintf("account %q balance is %s, expected %s", account.Name, actual.StringFixed(2), want.StringFixed(2)),
				AccountID: account.ID,
				Expected:  want.StringFixed(2),
				Actual:    actual.StringFixed(2),
			})
		}
	}

	res.OK = len(res.Issues) == 0
	return res
}

// RecomputeBalances returns the expected balance of each account derived from
// its initial balance and all valid transaction groups.
func RecomputeBalances(accounts []domain.Account, txs []domain.Transaction) map[string]decimal.Decimal {
	accountByID := make(map[string]domain.Account, len(accounts))
	expected := make(map[string]decimal.Decimal, len(accounts))
	for _, account := range accounts {
		accountByID[account.ID] = account
		initial, err := decimal.NewFromString(account.InitialBalance)
		if err != nil {
			initial = decimal.Zero
		}
		expected[account.ID] = initial
	}
	groups := make(map[string][]domain.Transaction)
	order := make([]string, 0)
	for _, tx := range txs {
		if _, exists := groups[tx.GroupID]; !exists {
			order = append(order, tx.GroupID)
		}
		groups[tx.GroupID] = append(groups[tx.GroupID], tx)
	}
	for _, groupID := range order {
		lines := groups[groupID]
		if len(lines) < 2 || len(lines)%2 != 0 {
			continue
		}
		first := lines[0]
		consistent := true
		for _, line := range lines[1:] {
			if line.Type != first.Type || line.SourceID != first.SourceID ||
				line.TargetID != first.TargetID || line.Amount.Currency != first.Amount.Currency ||
				!line.Amount.Amount.Equal(first.Amount.Amount) {
				consistent = false
				break
			}
		}
		if !consistent || !first.Amount.Amount.IsPositive() || first.SourceID == first.TargetID {
			continue
		}
		source, sourceOK := accountByID[first.SourceID]
		target, targetOK := accountByID[first.TargetID]
		if !sourceOK || !targetOK || first.Amount.Currency != source.Currency || first.Amount.Currency != target.Currency {
			continue
		}
		sourceDelta, targetDelta, ok := Deltas(first.Type, first.Amount.Amount)
		if !ok || !sourceDelta.Add(targetDelta).IsZero() {
			continue
		}
		expected[first.SourceID] = expected[first.SourceID].Add(sourceDelta)
		expected[first.TargetID] = expected[first.TargetID].Add(targetDelta)
	}
	return expected
}
