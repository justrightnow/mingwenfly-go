package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) CreateAccount(ctx context.Context, in domain.Account) (domain.Account, error) {
	if !in.Type.Valid() {
		return domain.Account{}, fmt.Errorf("invalid account type")
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	in.CreatedAt = time.Now().UTC()
	if in.InitialBalance == "" {
		in.InitialBalance = "0"
	}
	d, err := decimal.NewFromString(in.InitialBalance)
	if err != nil {
		return domain.Account{}, fmt.Errorf("invalid initial balance: %w", err)
	}
	in.Balance = d.StringFixed(2)
	err = s.exec(ctx, `INSERT INTO accounts
        (id,owner_id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at)
        VALUES (?,?,?,?,?,?,?,?,?,?)`,
		in.ID, s.owner(ctx), in.Name, string(in.Type), in.Currency, in.InitialBalance, in.Balance, in.IncludeNetWorth, in.Active, in.CreatedAt.Format(time.RFC3339Nano))
	return in, err
}

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.query(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Account
	for rows.Next() {
		var a domain.Account
		var typ, created string
		var include, active int
		if err := rows.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.InitialBalance, &a.Balance, &include, &active, &created); err != nil {
			return nil, err
		}
		a.Type = domain.AccountType(typ)
		a.IncludeNetWorth = include != 0
		a.Active = active != 0
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetAccount(ctx context.Context, id string) (domain.Account, error) {
	row := s.queryRow(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var a domain.Account
	var typ, created string
	var include, active int
	if err := row.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.InitialBalance, &a.Balance, &include, &active, &created); err != nil {
		return domain.Account{}, err
	}
	a.Type = domain.AccountType(typ)
	a.IncludeNetWorth = include != 0
	a.Active = active != 0
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, nil
}

func (s *Store) DeleteAccount(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		if _, err := tx.getAccountForUpdate(ctx, id); err != nil {
			return err
		}
		checks := []string{
			`SELECT COUNT(*) FROM transactions WHERE owner_id=? AND (source_id=? OR target_id=?)`,
			`SELECT COUNT(*) FROM recurrences WHERE owner_id=? AND (source_id=? OR target_id=?)`,
			`SELECT COUNT(*) FROM piggy_banks WHERE owner_id=? AND account_id=?`,
		}
		for i, q := range checks {
			var count int
			var args []any
			if i == 2 {
				args = []any{s.owner(ctx), id}
			} else {
				args = []any{s.owner(ctx), id, id}
			}
			if err := tx.queryRow(ctx, q, args...).Scan(&count); err != nil {
				return err
			}
			if count > 0 {
				return errors.New("account is in use by transactions, recurrences or piggy banks")
			}
		}
		return tx.exec(ctx, `DELETE FROM accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	})
}

// getAccountForUpdate reads one account inside the active transaction. On
// Postgres the row is locked until commit so concurrent balance mutations
// serialize instead of losing updates.
func (s *Store) getAccountForUpdate(ctx context.Context, id string) (domain.Account, error) {
	query := `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE id=? AND owner_id=?`
	if s.pg {
		query += ` FOR UPDATE`
	}
	row := s.queryRow(ctx, query, id, s.owner(ctx))
	var a domain.Account
	var typ, created string
	var include, active int
	if err := row.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.InitialBalance, &a.Balance, &include, &active, &created); err != nil {
		return domain.Account{}, err
	}
	a.Type = domain.AccountType(typ)
	a.IncludeNetWorth = include != 0
	a.Active = active != 0
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, nil
}

func (s *Store) setBalance(ctx context.Context, accountID, balance string) error {
	return s.exec(ctx, `UPDATE accounts SET balance=? WHERE id=? AND owner_id=?`, balance, accountID, s.owner(ctx))
}

// applyBalanceDeltas applies net deltas to accounts in deterministic ID order
// inside the active transaction. Locking in sorted order avoids deadlocks when
// two multi-account operations touch the same accounts in different orders.
func (s *Store) applyBalanceDeltas(ctx context.Context, deltas map[string]decimal.Decimal) error {
	if len(deltas) == 0 {
		return nil
	}
	ids := make([]string, 0, len(deltas))
	for id := range deltas {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		delta := deltas[id]
		if delta.IsZero() {
			continue
		}
		a, err := s.getAccountForUpdate(ctx, id)
		if err != nil {
			return err
		}
		current, err := decimal.NewFromString(a.Balance)
		if err != nil {
			return err
		}
		if err := s.setBalance(ctx, id, current.Add(delta).StringFixed(2)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpdateBalance(ctx context.Context, accountID string, delta decimal.Decimal) error {
	return s.withTx(ctx, func(tx *Store) error {
		return tx.applyBalanceDeltas(ctx, map[string]decimal.Decimal{accountID: delta})
	})
}

// TransferBetweenAccounts moves a positive amount from the from account to the to account.
func (s *Store) TransferBetweenAccounts(ctx context.Context, fromID, toID, currency string, delta decimal.Decimal) error {
	if fromID == toID {
		return errors.New("source and target accounts must be different")
	}
	return s.withTx(ctx, func(tx *Store) error {
		// Lock both accounts in sorted ID order before validating balances.
		ids := []string{fromID, toID}
		sort.Strings(ids)
		locked := make(map[string]domain.Account, 2)
		for _, id := range ids {
			a, err := tx.getAccountForUpdate(ctx, id)
			if err != nil {
				return err
			}
			locked[id] = a
		}
		from, to := locked[fromID], locked[toID]
		if from.Currency != to.Currency || (currency != "" && from.Currency != currency) {
			return errors.New("transfer accounts must use the same currency")
		}
		if from.Type != domain.AccountAsset && from.Type != domain.AccountCash {
			return errors.New("source account must be asset or cash")
		}
		if to.Type != domain.AccountAsset && to.Type != domain.AccountCash && to.Type != domain.AccountLiability &&
			to.Type != domain.AccountDebt && to.Type != domain.AccountLoan && to.Type != domain.AccountMortgage && to.Type != domain.AccountCreditCard {
			return errors.New("target account must be asset, cash or liability")
		}
		fromBalance, err := decimal.NewFromString(from.Balance)
		if err != nil {
			return err
		}
		toBalance, err := decimal.NewFromString(to.Balance)
		if err != nil {
			return err
		}
		if delta.LessThanOrEqual(decimal.Zero) {
			return errors.New("amount must be positive")
		}
		if fromBalance.LessThan(delta) {
			return errors.New("insufficient funds")
		}
		if err := tx.setBalance(ctx, fromID, fromBalance.Sub(delta).StringFixed(2)); err != nil {
			return err
		}
		return tx.setBalance(ctx, toID, toBalance.Add(delta).StringFixed(2))
	})
}

func (s *Store) UpdateAccount(ctx context.Context, in domain.Account) (domain.Account, error) {
	if in.ID == "" {
		return domain.Account{}, errors.New("account id is required")
	}
	if !in.Type.Valid() {
		return domain.Account{}, errors.New("invalid account type")
	}
	newInitial, err := decimal.NewFromString(in.InitialBalance)
	if err != nil {
		return domain.Account{}, fmt.Errorf("invalid initial balance: %w", err)
	}
	err = s.withTx(ctx, func(tx *Store) error {
		current, err := tx.getAccountForUpdate(ctx, in.ID)
		if err != nil {
			return err
		}
		if current.Currency != in.Currency {
			var used int
			if err := tx.queryRow(ctx, `SELECT COUNT(*) FROM transactions WHERE owner_id=? AND (source_id=? OR target_id=?)`, s.owner(ctx), in.ID, in.ID).Scan(&used); err != nil {
				return err
			}
			if used > 0 {
				return errors.New("cannot change currency of an account with transactions")
			}
		}
		oldInitial, err := decimal.NewFromString(current.InitialBalance)
		if err != nil {
			return err
		}
		balance, err := decimal.NewFromString(current.Balance)
		if err != nil {
			return err
		}
		// Initial balance is part of the ledger equation; keep the stored
		// balance aligned with the edit instead of creating a mismatch.
		nextBalance := balance.Add(newInitial.Sub(oldInitial)).StringFixed(2)
		if err := tx.exec(ctx, `UPDATE accounts SET name=?,type=?,currency=?,initial_balance=?,balance=?,include_net_worth=?,active=? WHERE id=? AND owner_id=?`,
			in.Name, string(in.Type), in.Currency, in.InitialBalance, nextBalance, in.IncludeNetWorth, in.Active, in.ID, s.owner(ctx)); err != nil {
			return err
		}
		in.Balance = nextBalance
		in.CreatedAt = current.CreatedAt
		return nil
	})
	return in, err
}
