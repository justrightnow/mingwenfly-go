package store

import (
	"context"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/ledger"
	"github.com/shopspring/decimal"
)

// BalanceChange records one account repaired from the journal.
type BalanceChange struct {
	AccountID  string `json:"account_id"`
	Name       string `json:"name"`
	OldBalance string `json:"old_balance"`
	NewBalance string `json:"new_balance"`
}

// ReconcileBalances recomputes every account balance from the active journal
// and writes all corrections in one transaction while holding table locks.
// A concurrent transaction cannot slip between the snapshot and the repair.
func (s *Store) ReconcileBalances(ctx context.Context) ([]domain.Account, []domain.Transaction, []BalanceChange, error) {
	var accounts []domain.Account
	var txs []domain.Transaction
	changes := []BalanceChange{}
	err := s.withTx(ctx, func(tx *Store) error {
		if err := tx.lockTable(ctx, "accounts"); err != nil {
			return err
		}
		if err := tx.lockTable(ctx, "transactions"); err != nil {
			return err
		}
		var err error
		accounts, err = tx.ListAccounts(ctx)
		if err != nil {
			return err
		}
		txs, err = tx.ListTransactions(ctx)
		if err != nil {
			return err
		}
		expected := ledger.RecomputeBalances(accounts, txs)
		for i, a := range accounts {
			want, ok := expected[a.ID]
			if !ok {
				continue
			}
			current, err := decimal.NewFromString(a.Balance)
			if err != nil || current.Equal(want) {
				continue
			}
			next := want.StringFixed(2)
			if err := tx.setBalance(ctx, a.ID, next); err != nil {
				return err
			}
			accounts[i].Balance = next
			changes = append(changes, BalanceChange{
				AccountID: a.ID, Name: a.Name, OldBalance: current.StringFixed(2), NewBalance: next,
			})
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return accounts, txs, changes, nil
}
