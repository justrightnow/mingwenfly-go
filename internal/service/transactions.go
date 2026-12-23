package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/justrightnow/mingwenfly-go/internal/rules"
	"github.com/shopspring/decimal"
)

// TransactionService orchestrates transaction preparation, persistence and
// post-commit side effects.
type TransactionService struct{ *Service }

// TransactionSplitRequest is one split in a transaction creation request.
type TransactionSplitRequest struct {
	SourceID    string   `json:"source_id"`
	TargetID    string   `json:"target_id"`
	Amount      string   `json:"amount"`
	Currency    string   `json:"currency"`
	Description string   `json:"description"`
	CategoryID  string   `json:"category_id"`
	BudgetID    string   `json:"budget_id"`
	Notes       string   `json:"notes"`
	TagIDs      []string `json:"tag_ids"`
}

// CreateTransactionRequest is the transport-neutral transaction input.
type CreateTransactionRequest struct {
	Type         domain.TransactionType    `json:"type"`
	SourceID     string                    `json:"source_id"`
	TargetID     string                    `json:"target_id"`
	Amount       string                    `json:"amount"`
	Currency     string                    `json:"currency"`
	Description  string                    `json:"description"`
	Date         string                    `json:"date"`
	CategoryID   string                    `json:"category_id"`
	BudgetID     string                    `json:"budget_id"`
	TagIDs       []string                  `json:"tag_ids"`
	ExternalID   string                    `json:"external_id"`
	Notes        string                    `json:"notes"`
	PiggyBankID  string                    `json:"piggy_bank_id"`
	Cleared      bool                      `json:"cleared"`
	Reconciled   bool                      `json:"reconciled"`
	RecurrenceID string                    `json:"recurrence_id"`
	Splits       []TransactionSplitRequest `json:"splits"`
}

// TransactionResult is the result of creating a transaction group.
type TransactionResult struct {
	Transactions []domain.Transaction
	GroupID      string
}

type splitSpec struct {
	SourceID    string
	TargetID    string
	Amount      domain.Money
	Description string
	CategoryID  string
	BudgetID    string
	Notes       string
	TagIDs      []string
}

// PreparedTransaction is a validated transaction batch ready to persist.
type PreparedTransaction struct {
	GroupID   string
	Lines     []domain.Transaction
	Deltas    map[string]decimal.Decimal
	Specs     int
	Total     decimal.Decimal
	BudgetIDs map[string]bool
}

// PrepareTransaction validates a request, applies active rules, and builds the
// journal lines and net balance deltas without writing anything.
func (s TransactionService) PrepareTransaction(ctx context.Context, in CreateTransactionRequest) (PreparedTransaction, error) {
	if !in.Type.Valid() {
		return PreparedTransaction{}, Validation(errors.New("invalid transaction type"))
	}
	date := time.Now().UTC()
	var err error
	if in.Date != "" {
		date, err = time.Parse(time.RFC3339, in.Date)
		if err != nil {
			return PreparedTransaction{}, Validation(fmt.Errorf("invalid date: %w", err))
		}
	}
	if len(in.Splits) == 1 {
		return PreparedTransaction{}, Validation(errors.New("splits must contain at least 2 entries"))
	}
	specs := make([]splitSpec, 0, max(1, len(in.Splits)))
	if len(in.Splits) >= 2 {
		for i, sp := range in.Splits {
			sourceID := strings.TrimSpace(sp.SourceID)
			if sourceID == "" {
				sourceID = in.SourceID
			}
			targetID := strings.TrimSpace(sp.TargetID)
			if targetID == "" {
				targetID = in.TargetID
			}
			amount := strings.TrimSpace(sp.Amount)
			if amount == "" {
				return PreparedTransaction{}, Validation(fmt.Errorf("split %d: amount is required", i+1))
			}
			currency := sp.Currency
			if currency == "" {
				currency = in.Currency
			}
			money, err := domain.NewMoney(amount, currency)
			if err != nil {
				return PreparedTransaction{}, Validation(fmt.Errorf("split %d: %w", i+1, err))
			}
			description := sp.Description
			if description == "" {
				description = in.Description
			}
			categoryID := sp.CategoryID
			if categoryID == "" {
				categoryID = in.CategoryID
			}
			budgetID := sp.BudgetID
			if budgetID == "" {
				budgetID = in.BudgetID
			}
			notes := sp.Notes
			if notes == "" {
				notes = in.Notes
			}
			tagIDs := sp.TagIDs
			if tagIDs == nil {
				tagIDs = in.TagIDs
			}
			specs = append(specs, splitSpec{
				SourceID: sourceID, TargetID: targetID, Amount: money,
				Description: description, CategoryID: categoryID, BudgetID: budgetID,
				Notes: notes, TagIDs: tagIDs,
			})
		}
	} else {
		money, err := domain.NewMoney(in.Amount, in.Currency)
		if err != nil {
			return PreparedTransaction{}, Validation(err)
		}
		specs = append(specs, splitSpec{
			SourceID: in.SourceID, TargetID: in.TargetID, Amount: money,
			Description: in.Description, CategoryID: in.CategoryID, BudgetID: in.BudgetID,
			Notes: in.Notes, TagIDs: in.TagIDs,
		})
	}

	groupID := uuid.NewString()
	now := time.Now().UTC()
	ruleList, _ := s.Rules.Active(ctx)
	lines := make([]domain.Transaction, 0, len(specs)*2)
	deltas := make(map[string]decimal.Decimal, len(specs)*2)
	budgetIDs := make(map[string]bool)
	total := decimal.Zero
	for i, sp := range specs {
		src, err := s.Store.GetAccount(ctx, sp.SourceID)
		if err != nil {
			return PreparedTransaction{}, Validation(errors.New("source account not found"))
		}
		target, err := s.Store.GetAccount(ctx, sp.TargetID)
		if err != nil {
			return PreparedTransaction{}, Validation(errors.New("target account not found"))
		}
		if err := ledger.ValidateMovement(in.Type, src, target, sp.Amount.Amount, sp.Amount.Currency); err != nil {
			if len(specs) > 1 {
				return PreparedTransaction{}, Validation(fmt.Errorf("split %d: %w", i+1, err))
			}
			return PreparedTransaction{}, Validation(err)
		}
		pairID := uuid.NewString()
		left := domain.Transaction{
			ID: uuid.NewString(), GroupID: groupID, PairID: pairID, Type: in.Type, SourceID: sp.SourceID, TargetID: sp.TargetID,
			Amount: sp.Amount, Description: sp.Description, Date: date, CategoryID: sp.CategoryID,
			BudgetID: sp.BudgetID, TagIDs: sp.TagIDs, ExternalID: in.ExternalID, Notes: sp.Notes,
			PiggyBankID: in.PiggyBankID, Cleared: in.Cleared, Reconciled: in.Reconciled, RecurrenceID: in.RecurrenceID, CreatedAt: now,
		}
		left = rules.Apply(left, ruleList)
		right := left
		right.ID = uuid.NewString()
		right.TagIDs = append([]string(nil), left.TagIDs...)
		lines = append(lines, left, right)

		sourceDelta, targetDelta, ok := ledger.Deltas(in.Type, sp.Amount.Amount)
		if !ok {
			return PreparedTransaction{}, Validation(errors.New("invalid transaction type"))
		}
		deltas[sp.SourceID] = deltas[sp.SourceID].Add(sourceDelta)
		deltas[sp.TargetID] = deltas[sp.TargetID].Add(targetDelta)
		total = total.Add(sp.Amount.Amount)
		if left.Type == domain.TxWithdrawal && left.BudgetID != "" {
			budgetIDs[left.BudgetID] = true
		}
	}
	return PreparedTransaction{
		GroupID: groupID, Lines: lines, Deltas: deltas, Specs: len(specs), Total: total, BudgetIDs: budgetIDs,
	}, nil
}

// EmitTransactionCreated performs post-commit side effects shared by direct
// transactions, imports and recurrence execution.
func (s TransactionService) EmitTransactionCreated(ctx context.Context, prep PreparedTransaction) {
	first := prep.Lines[0]
	eventAmount := first.Amount.String()
	if prep.Specs > 1 {
		eventAmount = prep.Total.StringFixed(2)
	}
	s.DispatchEvent(ctx, "transaction.created", map[string]any{
		"group_id":    prep.GroupID,
		"type":        string(first.Type),
		"source_id":   first.SourceID,
		"target_id":   first.TargetID,
		"amount":      eventAmount,
		"currency":    first.Amount.Currency,
		"description": first.Description,
		"date":        first.Date.Format(time.RFC3339),
		"category_id": first.CategoryID,
		"budget_id":   first.BudgetID,
		"splits":      prep.Specs,
	})
	if len(prep.BudgetIDs) == 0 {
		return
	}
	if txs, err := s.Store.ListTransactions(ctx); err == nil {
		for budgetID := range prep.BudgetIDs {
			budget, err := s.Store.GetBudget(ctx, budgetID)
			if err != nil {
				continue
			}
			budget = s.Budgets.RolloverBudget(ctx, budget)
			usage := ComputeBudgetUsage(budget, txs, budget.StartDate, budget.EndDate)
			if !usage.OverBudget {
				continue
			}
			message := fmt.Sprintf("Budget %q spent %s of %s (%.1f%%)", budget.Name, usage.Spent, budget.Amount, usage.Percent)
			s.CreateNotification(ctx, "Budget exceeded: "+budget.Name, message, "warning")
			s.DispatchEvent(ctx, "budget.over_budget", map[string]any{
				"budget_id": budget.ID, "name": budget.Name, "amount": budget.Amount,
				"spent": usage.Spent, "remaining": usage.Remaining, "percent": usage.Percent,
			})
		}
	}
}

// CreateTransaction persists a validated transaction group and emits events.
func (s TransactionService) CreateTransaction(ctx context.Context, in CreateTransactionRequest) (TransactionResult, error) {
	prep, err := s.PrepareTransaction(ctx, in)
	if err != nil {
		return TransactionResult{}, err
	}
	if err := s.Store.CreateTransactionsWithBalances(ctx, prep.Lines, prep.Deltas); err != nil {
		return TransactionResult{}, Internal(err)
	}
	s.EmitTransactionCreated(ctx, prep)
	return TransactionResult{Transactions: prep.Lines, GroupID: prep.GroupID}, nil
}

// TransactionUpdateRequest describes editable transaction metadata.
type TransactionUpdateRequest struct {
	Description *string   `json:"description"`
	CategoryID  *string   `json:"category_id"`
	BudgetID    *string   `json:"budget_id"`
	Notes       *string   `json:"notes"`
	Cleared     *bool     `json:"cleared"`
	Reconciled  *bool     `json:"reconciled"`
	TagIDs      *[]string `json:"tag_ids"`
}

// GetTransaction returns a transaction with links attached.
func (s TransactionService) GetTransaction(ctx context.Context, id string) (domain.Transaction, error) {
	tx, err := s.Store.GetTransaction(ctx, id)
	if err != nil || tx.Deleted {
		return domain.Transaction{}, NotFound(errors.New("transaction not found"))
	}
	if links, err := s.Store.ListTransactionLinks(ctx, tx.ID, ""); err == nil {
		tx.Links = links
	}
	return tx, nil
}

// UpdateTransaction updates one movement pair atomically.
func (s TransactionService) UpdateTransaction(ctx context.Context, id string, in TransactionUpdateRequest) (domain.Transaction, error) {
	tx, err := s.Store.GetTransaction(ctx, id)
	if err != nil || tx.Deleted {
		return domain.Transaction{}, NotFound(errors.New("transaction not found"))
	}
	oldPairID := tx.PairID
	if in.Description != nil {
		tx.Description = *in.Description
	}
	if in.CategoryID != nil {
		tx.CategoryID = *in.CategoryID
	}
	if in.BudgetID != nil {
		tx.BudgetID = *in.BudgetID
	}
	if in.Notes != nil {
		tx.Notes = *in.Notes
	}
	if in.Cleared != nil {
		tx.Cleared = *in.Cleared
	}
	if in.Reconciled != nil {
		tx.Reconciled = *in.Reconciled
		if tx.Reconciled && in.Cleared == nil {
			tx.Cleared = true
		}
	}
	if in.TagIDs != nil {
		tx.TagIDs = *in.TagIDs
	}
	count, err := s.Store.UpdateTransactionPair(ctx, tx.GroupID, oldPairID, tx, in.TagIDs != nil)
	if err != nil {
		return domain.Transaction{}, Internal(err)
	}
	if count == 0 {
		return domain.Transaction{}, NotFound(errors.New("transaction not found"))
	}
	updated, err := s.Store.GetTransaction(ctx, tx.ID)
	if err != nil {
		return domain.Transaction{}, Internal(err)
	}
	if links, err := s.Store.ListTransactionLinks(ctx, updated.ID, ""); err == nil {
		updated.Links = links
	}
	return updated, nil
}

// ReconcileTransaction marks a transaction reconciled/cleared.
func (s TransactionService) ReconcileTransaction(ctx context.Context, id string, reconciled, cleared *bool) (domain.Transaction, error) {
	tx, err := s.Store.GetTransaction(ctx, id)
	if err != nil || tx.Deleted {
		return domain.Transaction{}, NotFound(errors.New("transaction not found"))
	}
	rec := true
	if reconciled != nil {
		rec = *reconciled
	}
	clr := rec
	if cleared != nil {
		clr = *cleared
	}
	if err := s.Store.SetTransactionReconciled(ctx, tx.ID, rec, clr); err != nil {
		return domain.Transaction{}, Internal(err)
	}
	updated, err := s.Store.GetTransaction(ctx, tx.ID)
	if err != nil {
		return domain.Transaction{}, Internal(err)
	}
	if links, err := s.Store.ListTransactionLinks(ctx, updated.ID, ""); err == nil {
		updated.Links = links
	}
	return updated, nil
}
