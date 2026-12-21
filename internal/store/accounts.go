package store

import (
	"context"
	"errors"
	"fmt"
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
	return s.exec(ctx, `DELETE FROM accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) UpdateBalance(ctx context.Context, accountID string, delta decimal.Decimal) error {
	a, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return err
	}
	current, err := decimal.NewFromString(a.Balance)
	if err != nil {
		return err
	}
	next := current.Add(delta).StringFixed(2)
	return s.exec(ctx, `UPDATE accounts SET balance=? WHERE id=? AND owner_id=?`, next, accountID, s.owner(ctx))
}

// TransferBetweenAccounts moves a positive amount from the from account to the to account.
func (s *Store) TransferBetweenAccounts(ctx context.Context, fromID, toID string, delta decimal.Decimal) error {
	from, err := s.GetAccount(ctx, fromID)
	if err != nil {
		return err
	}
	to, err := s.GetAccount(ctx, toID)
	if err != nil {
		return err
	}
	if from.Currency != to.Currency {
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
	if delta.LessThanOrEqual(decimal.Zero) {
		return errors.New("amount must be positive")
	}
	if fromBalance.LessThan(delta) {
		return errors.New("insufficient funds")
	}
	if err := s.UpdateBalance(ctx, fromID, delta.Neg()); err != nil {
		return err
	}
	return s.UpdateBalance(ctx, toID, delta)
}

func (s *Store) UpdateAccount(ctx context.Context, in domain.Account) (domain.Account, error) {
	if in.ID == "" {
		return domain.Account{}, errors.New("account id is required")
	}
	if !in.Type.Valid() {
		return domain.Account{}, errors.New("invalid account type")
	}
	if _, err := decimal.NewFromString(in.InitialBalance); err != nil {
		return domain.Account{}, fmt.Errorf("invalid initial balance: %w", err)
	}
	err := s.exec(ctx, `UPDATE accounts SET name=?,type=?,currency=?,initial_balance=?,include_net_worth=?,active=? WHERE id=? AND owner_id=?`,
		in.Name, string(in.Type), in.Currency, in.InitialBalance, in.IncludeNetWorth, in.Active, in.ID, s.owner(ctx))
	return in, err
}
