package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) CreatePiggyBank(ctx context.Context, in domain.PiggyBank) (domain.PiggyBank, error) {
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.CurrentAmount == "" {
		in.CurrentAmount = "0"
	}
	if _, err := decimal.NewFromString(in.CurrentAmount); err != nil {
		return domain.PiggyBank{}, fmt.Errorf("invalid current amount: %w", err)
	}
	date := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.Format(time.RFC3339)
	}
	err := s.exec(ctx, `INSERT INTO piggy_banks(id,owner_id,name,account_id,target_amount,currency,current_amount,start_date,target_date,notes,active) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		in.ID, s.owner(ctx), in.Name, in.AccountID, nullString(in.TargetAmount), in.Currency, in.CurrentAmount,
		date(in.StartDate), date(in.TargetDate), in.Notes, in.Active)
	return in, err
}

func (s *Store) ListPiggyBanks(ctx context.Context) ([]domain.PiggyBank, error) {
	rows, err := s.query(ctx, `SELECT id,name,account_id,target_amount,currency,current_amount,start_date,target_date,notes,active FROM piggy_banks WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PiggyBank
	for rows.Next() {
		var b domain.PiggyBank
		var target, start, targetDate sql.NullString
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.AccountID, &target, &b.Currency, &b.CurrentAmount, &start, &targetDate, &b.Notes, &active); err != nil {
			return nil, err
		}
		b.TargetAmount = target.String
		if start.Valid {
			b.StartDate, _ = time.Parse(time.RFC3339, start.String)
		}
		if targetDate.Valid {
			b.TargetDate, _ = time.Parse(time.RFC3339, targetDate.String)
		}
		b.Active = active != 0
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) getPiggyBankForUpdate(ctx context.Context, id string) (domain.PiggyBank, error) {
	query := `SELECT id,name,account_id,target_amount,currency,current_amount,start_date,target_date,notes,active FROM piggy_banks WHERE id=? AND owner_id=?`
	if s.pg {
		query += ` FOR UPDATE`
	}
	row := s.queryRow(ctx, query, id, s.owner(ctx))
	var b domain.PiggyBank
	var target, start, targetDate sql.NullString
	var active int
	if err := row.Scan(&b.ID, &b.Name, &b.AccountID, &target, &b.Currency, &b.CurrentAmount, &start, &targetDate, &b.Notes, &active); err != nil {
		return domain.PiggyBank{}, err
	}
	b.TargetAmount = target.String
	if start.Valid {
		b.StartDate, _ = time.Parse(time.RFC3339, start.String)
	}
	if targetDate.Valid {
		b.TargetDate, _ = time.Parse(time.RFC3339, targetDate.String)
	}
	b.Active = active != 0
	return b, nil
}

// MovePiggyBank reserves or releases funds atomically. A deposit reduces the
// linked account balance and increases the reservation; a withdrawal does the
// reverse and may not take the reservation below zero.
func (s *Store) MovePiggyBank(ctx context.Context, id string, deposit bool, delta decimal.Decimal) (domain.PiggyBank, error) {
	if !delta.IsPositive() {
		return domain.PiggyBank{}, errors.New("amount must be a positive decimal")
	}
	var out domain.PiggyBank
	err := s.withTx(ctx, func(tx *Store) error {
		b, err := tx.getPiggyBankForUpdate(ctx, id)
		if err != nil {
			return err
		}
		current, err := decimal.NewFromString(b.CurrentAmount)
		if err != nil {
			return err
		}
		signed := delta
		accountDelta := delta.Neg()
		if !deposit {
			signed = delta.Neg()
			accountDelta = delta
		}
		next := current.Add(signed)
		if next.LessThan(decimal.Zero) {
			return errors.New("piggy bank cannot have a negative balance")
		}
		account, err := tx.getAccountForUpdate(ctx, b.AccountID)
		if err != nil {
			return err
		}
		balance, err := decimal.NewFromString(account.Balance)
		if err != nil {
			return err
		}
		if err := tx.setBalance(ctx, b.AccountID, balance.Add(accountDelta).StringFixed(2)); err != nil {
			return err
		}
		b.CurrentAmount = next.StringFixed(2)
		if err := tx.exec(ctx, `UPDATE piggy_banks SET current_amount=? WHERE id=? AND owner_id=?`, b.CurrentAmount, id, s.owner(ctx)); err != nil {
			return err
		}
		out = b
		return nil
	})
	return out, err
}

func (s *Store) UpdatePiggyBankAmount(ctx context.Context, id string, delta decimal.Decimal) (domain.PiggyBank, error) {
	deposit := delta.IsPositive()
	if delta.IsZero() {
		return domain.PiggyBank{}, errors.New("amount must be a positive decimal")
	}
	amount := delta
	if amount.IsNegative() {
		amount = amount.Neg()
	}
	return s.MovePiggyBank(ctx, id, deposit, amount)
}
