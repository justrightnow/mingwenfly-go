// Package ledger implements double-entry consistency checks for the store.
package ledger

import (
	"fmt"
	"slices"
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

type pairRep struct {
	line  domain.Transaction
	pairs int
}

func sameJournalLine(a, b domain.Transaction) bool {
	return a.GroupID == b.GroupID &&
		a.PairID == b.PairID &&
		a.Type == b.Type &&
		a.SourceID == b.SourceID &&
		a.TargetID == b.TargetID &&
		a.Amount.Currency == b.Amount.Currency &&
		a.Amount.Amount.Equal(b.Amount.Amount) &&
		a.Description == b.Description &&
		a.Date.Equal(b.Date) &&
		a.CategoryID == b.CategoryID &&
		a.BudgetID == b.BudgetID &&
		a.ExternalID == b.ExternalID &&
		a.Notes == b.Notes &&
		a.PiggyBankID == b.PiggyBankID &&
		a.Cleared == b.Cleared &&
		a.Reconciled == b.Reconciled &&
		a.RecurrenceID == b.RecurrenceID &&
		slices.Equal(a.TagIDs, b.TagIDs)
}

// groupPairs groups identical mirrored journal lines. A normal transaction has
// two identical lines; a split transaction has two identical lines per split.
func groupPairs(lines []domain.Transaction) ([]pairRep, bool) {
	if len(lines) < 2 || len(lines)%2 != 0 {
		return nil, false
	}
	counts := make(map[string]int, len(lines))
	order := make([]string, 0, len(lines))
	reps := make(map[string]domain.Transaction, len(lines))
	for _, line := range lines {
		key := line.PairID
		if rep, ok := reps[key]; ok {
			if !sameJournalLine(rep, line) {
				return nil, false
			}
		} else {
			order = append(order, key)
			reps[key] = line
		}
		counts[key]++
	}
	out := make([]pairRep, 0, len(order))
	for _, key := range order {
		if counts[key]%2 != 0 {
			return nil, false
		}
		out = append(out, pairRep{line: reps[key], pairs: counts[key] / 2})
	}
	return out, true
}

type groupMovement struct {
	sourceID, targetID       string
	sourceDelta, targetDelta decimal.Decimal
	pairs                    int
}

// validatePair checks one movement representative against the account set.
// It returns the balance movement when valid and reports issues otherwise.
func validatePair(line domain.Transaction, accountByID map[string]domain.Account, groupID string, add func(Issue)) (groupMovement, bool) {
	ok := true
	source, sourceOK := accountByID[line.SourceID]
	target, targetOK := accountByID[line.TargetID]
	if !sourceOK {
		add(Issue{
			Code:          "missing_account",
			Message:       fmt.Sprintf("transaction %s references missing source account %s", line.ID, line.SourceID),
			GroupID:       groupID,
			TransactionID: line.ID,
			AccountID:     line.SourceID,
		})
		ok = false
	}
	if !targetOK {
		add(Issue{
			Code:          "missing_account",
			Message:       fmt.Sprintf("transaction %s references missing target account %s", line.ID, line.TargetID),
			GroupID:       groupID,
			TransactionID: line.ID,
			AccountID:     line.TargetID,
		})
		ok = false
	}
	if !line.Amount.Amount.IsPositive() {
		add(Issue{
			Code:          "invalid_amount",
			Message:       fmt.Sprintf("transaction %s has non-positive amount %s", line.ID, line.Amount.Amount.String()),
			GroupID:       groupID,
			TransactionID: line.ID,
		})
		ok = false
	}
	if line.SourceID == line.TargetID {
		add(Issue{
			Code:          "self_transfer",
			Message:       fmt.Sprintf("transaction %s uses the same account as source and target", line.ID),
			GroupID:       groupID,
			TransactionID: line.ID,
			AccountID:     line.SourceID,
		})
		ok = false
	}
	if sourceOK && line.Amount.Currency != source.Currency {
		add(Issue{
			Code:          "currency_mismatch",
			Message:       fmt.Sprintf("transaction %s currency %s does not match source account currency %s", line.ID, line.Amount.Currency, source.Currency),
			GroupID:       groupID,
			TransactionID: line.ID,
			AccountID:     source.ID,
		})
		ok = false
	}
	if targetOK && line.Amount.Currency != target.Currency {
		add(Issue{
			Code:          "currency_mismatch",
			Message:       fmt.Sprintf("transaction %s currency %s does not match target account currency %s", line.ID, line.Amount.Currency, target.Currency),
			GroupID:       groupID,
			TransactionID: line.ID,
			AccountID:     target.ID,
		})
		ok = false
	}
	sourceDelta, targetDelta, validType := Deltas(line.Type, line.Amount.Amount)
	if !validType {
		add(Issue{
			Code:          "invalid_type",
			Message:       fmt.Sprintf("transaction %s has invalid type %q", line.ID, line.Type),
			GroupID:       groupID,
			TransactionID: line.ID,
		})
		ok = false
	} else if !sourceDelta.Add(targetDelta).IsZero() {
		add(Issue{
			Code:          "unbalanced_group",
			Message:       fmt.Sprintf("transaction group %s does not balance to zero", groupID),
			GroupID:       groupID,
			TransactionID: line.ID,
		})
		ok = false
	}
	return groupMovement{
		sourceID: line.SourceID, targetID: line.TargetID,
		sourceDelta: sourceDelta, targetDelta: targetDelta,
	}, ok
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

		pairs, paired := groupPairs(lines)
		if !paired {
			if !groupIssue {
				add(Issue{
					Code:          "inconsistent_group",
					Message:       fmt.Sprintf("transaction group %s contains mismatched journal lines", groupID),
					GroupID:       groupID,
					TransactionID: first.ID,
				})
			}
			groupIssue = true
		}

		movements := make([]groupMovement, 0, len(pairs))
		for _, pair := range pairs {
			movement, ok := validatePair(pair.line, accountByID, groupID, add)
			if !ok {
				groupIssue = true
				continue
			}
			movement.pairs = pair.pairs
			movements = append(movements, movement)
		}
		if groupIssue {
			continue
		}
		for _, movement := range movements {
			factor := decimal.NewFromInt(int64(movement.pairs))
			expected[movement.sourceID] = expected[movement.sourceID].Add(movement.sourceDelta.Mul(factor))
			expected[movement.targetID] = expected[movement.targetID].Add(movement.targetDelta.Mul(factor))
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
	noop := func(Issue) {}
	for _, groupID := range order {
		pairs, ok := groupPairs(groups[groupID])
		if !ok {
			continue
		}
		movements := make([]groupMovement, 0, len(pairs))
		valid := true
		for _, pair := range pairs {
			movement, pairOK := validatePair(pair.line, accountByID, groupID, noop)
			if !pairOK {
				valid = false
				break
			}
			movement.pairs = pair.pairs
			movements = append(movements, movement)
		}
		if !valid {
			continue
		}
		for _, movement := range movements {
			factor := decimal.NewFromInt(int64(movement.pairs))
			expected[movement.sourceID] = expected[movement.sourceID].Add(movement.sourceDelta.Mul(factor))
			expected[movement.targetID] = expected[movement.targetID].Add(movement.targetDelta.Mul(factor))
		}
	}
	return expected
}
