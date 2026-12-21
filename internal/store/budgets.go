package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) CreateBudget(ctx context.Context, b domain.BudgetLimit) (domain.BudgetLimit, error) {
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	if b.AutoBudgetType == "" {
		b.AutoBudgetType = "none"
	}
	err := s.exec(ctx, `INSERT INTO budgets(id,owner_id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, s.owner(ctx), b.Name, b.Amount, b.Currency, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339), b.Active, b.Notes,
		b.AutoBudgetType, b.AutoBudgetAmount, b.AutoBudgetPeriod)
	return b, err
}

func (s *Store) ListBudgets(ctx context.Context) ([]domain.BudgetLimit, error) {
	rows, err := s.query(ctx, `SELECT id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period FROM budgets WHERE owner_id=? ORDER BY start_date`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.BudgetLimit
	for rows.Next() {
		var b domain.BudgetLimit
		var start, end string
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &start, &end, &active, &b.Notes, &b.AutoBudgetType, &b.AutoBudgetAmount, &b.AutoBudgetPeriod); err != nil {
			return nil, err
		}
		b.StartDate, _ = time.Parse(time.RFC3339, start)
		b.EndDate, _ = time.Parse(time.RFC3339, end)
		b.Active = active != 0
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetBudget(ctx context.Context, id string) (domain.BudgetLimit, error) {
	row := s.queryRow(ctx, `SELECT id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period FROM budgets WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var b domain.BudgetLimit
	var start, end string
	var active int
	if err := row.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &start, &end, &active, &b.Notes, &b.AutoBudgetType, &b.AutoBudgetAmount, &b.AutoBudgetPeriod); err != nil {
		return domain.BudgetLimit{}, err
	}
	b.StartDate, _ = time.Parse(time.RFC3339, start)
	b.EndDate, _ = time.Parse(time.RFC3339, end)
	b.Active = active != 0
	return b, nil
}

func (s *Store) UpdateBudget(ctx context.Context, b domain.BudgetLimit) (domain.BudgetLimit, error) {
	if _, err := decimal.NewFromString(b.Amount); err != nil {
		return domain.BudgetLimit{}, fmt.Errorf("invalid amount: %w", err)
	}
	if b.AutoBudgetType == "" {
		b.AutoBudgetType = "none"
	}
	err := s.exec(ctx, `UPDATE budgets SET name=?,amount=?,currency=?,start_date=?,end_date=?,active=?,notes=?,auto_budget_type=?,auto_budget_amount=?,auto_budget_period=? WHERE id=? AND owner_id=?`,
		b.Name, b.Amount, b.Currency, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339), b.Active, b.Notes,
		b.AutoBudgetType, b.AutoBudgetAmount, b.AutoBudgetPeriod, b.ID, s.owner(ctx))
	return b, err
}

// AdvanceBudgetPeriod updates only the rolled period and amount when the stored
// end_date still matches oldEnd. It prevents a concurrent budget edit from
// being overwritten by a stale rollover calculation.
func (s *Store) AdvanceBudgetPeriod(ctx context.Context, b domain.BudgetLimit, oldEnd time.Time) (domain.BudgetLimit, bool, error) {
	ok := false
	err := s.withTx(ctx, func(tx *Store) error {
		res, err := tx.tx.ExecContext(ctx, tx.bind(`UPDATE budgets SET amount=?,start_date=?,end_date=? WHERE id=? AND owner_id=? AND end_date=?`),
			b.Amount, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339), b.ID, s.owner(ctx), oldEnd.Format(time.RFC3339))
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		ok = n > 0
		return nil
	})
	return b, ok, err
}

func (s *Store) DeleteBudget(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.exec(ctx, `UPDATE transactions SET budget_id=NULL WHERE owner_id=? AND budget_id=?`, s.owner(ctx), id); err != nil {
			return err
		}
		return tx.exec(ctx, `DELETE FROM budgets WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	})
}
