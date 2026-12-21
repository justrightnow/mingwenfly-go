package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func normalizeRecurrenceDefaults(r domain.Recurrence) domain.Recurrence {
	if r.RepeatType == "" {
		r.RepeatType = "n_days"
	}
	if r.RepeatEvery <= 0 {
		if r.IntervalDays > 0 {
			r.RepeatEvery = r.IntervalDays
		} else {
			r.RepeatEvery = 1
		}
	}
	if r.RepeatType == "n_days" {
		r.IntervalDays = r.RepeatEvery
	} else if r.IntervalDays <= 0 {
		r.IntervalDays = 1
	}
	return r
}

func (s *Store) CreateRecurrence(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	r = normalizeRecurrenceDefaults(r)
	err := s.exec(ctx, `INSERT INTO recurrences(id,owner_id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active,repeat_type,repeat_every,repeat_until,remaining_repetitions) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, s.owner(ctx), r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description,
		nullString(r.CategoryID), r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active,
		r.RepeatType, r.RepeatEvery, nullTime(r.RepeatUntil), r.RemainingRepetitions)
	return r, err
}

func (s *Store) scanRecurrence(scan func(dest ...any) error) (domain.Recurrence, error) {
	var r domain.Recurrence
	var typ, start, next string
	var category, until sql.NullString
	var active int
	if err := scan(&r.ID, &r.Name, &typ, &r.SourceID, &r.TargetID, &r.Amount, &r.Currency, &r.Description, &category,
		&start, &r.IntervalDays, &next, &active, &r.RepeatType, &r.RepeatEvery, &until, &r.RemainingRepetitions); err != nil {
		return domain.Recurrence{}, err
	}
	r.Type = domain.TransactionType(typ)
	r.CategoryID = category.String
	r.StartDate, _ = time.Parse(time.RFC3339, start)
	r.NextDate, _ = time.Parse(time.RFC3339, next)
	r.Active = active != 0
	if until.Valid && until.String != "" {
		r.RepeatUntil, _ = time.Parse(time.RFC3339, until.String)
	}
	return r, nil
}

const recurrenceColumns = `id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active,repeat_type,repeat_every,repeat_until,remaining_repetitions`

func (s *Store) GetRecurrence(ctx context.Context, id string) (domain.Recurrence, error) {
	row := s.queryRow(ctx, `SELECT `+recurrenceColumns+` FROM recurrences WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	return s.scanRecurrence(row.Scan)
}

func (s *Store) ListRecurrences(ctx context.Context) ([]domain.Recurrence, error) {
	rows, err := s.query(ctx, `SELECT `+recurrenceColumns+` FROM recurrences WHERE owner_id=? ORDER BY next_date`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Recurrence
	for rows.Next() {
		r, err := s.scanRecurrence(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRecurrenceNextDate(ctx context.Context, id string, next time.Time) error {
	return s.exec(ctx, `UPDATE recurrences SET next_date=? WHERE id=? AND owner_id=?`, next.Format(time.RFC3339), id, s.owner(ctx))
}

func (s *Store) UpdateRecurrence(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	r = normalizeRecurrenceDefaults(r)
	err := s.exec(ctx, `UPDATE recurrences SET name=?,type=?,source_id=?,target_id=?,amount=?,currency=?,description=?,category_id=?,start_date=?,interval_days=?,next_date=?,active=?,repeat_type=?,repeat_every=?,repeat_until=?,remaining_repetitions=? WHERE id=? AND owner_id=?`,
		r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description, nullString(r.CategoryID),
		r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active,
		r.RepeatType, r.RepeatEvery, nullTime(r.RepeatUntil), r.RemainingRepetitions, r.ID, s.owner(ctx))
	return r, err
}

func (s *Store) DeleteRecurrence(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM recurrences WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}
