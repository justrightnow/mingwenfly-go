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

func (s *Store) UpdatePiggyBankAmount(ctx context.Context, id string, delta decimal.Decimal) (domain.PiggyBank, error) {
	items, err := s.ListPiggyBanks(ctx)
	if err != nil {
		return domain.PiggyBank{}, err
	}
	for _, b := range items {
		if b.ID != id {
			continue
		}
		current, err := decimal.NewFromString(b.CurrentAmount)
		if err != nil {
			return domain.PiggyBank{}, err
		}
		next := current.Add(delta)
		if next.LessThan(decimal.Zero) {
			return domain.PiggyBank{}, errors.New("piggy bank cannot have a negative balance")
		}
		b.CurrentAmount = next.StringFixed(2)
		if err := s.exec(ctx, `UPDATE piggy_banks SET current_amount=? WHERE id=? AND owner_id=?`, b.CurrentAmount, id, s.owner(ctx)); err != nil {
			return domain.PiggyBank{}, err
		}
		return b, nil
	}
	return domain.PiggyBank{}, errors.New("piggy bank not found")
}
