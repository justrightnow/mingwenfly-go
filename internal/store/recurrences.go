package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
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

func (s *Store) getRecurrenceForUpdate(ctx context.Context, id string) (domain.Recurrence, error) {
	query := `SELECT ` + recurrenceColumns + ` FROM recurrences WHERE id=? AND owner_id=?`
	if s.pg {
		query += ` FOR UPDATE`
	}
	row := s.queryRow(ctx, query, id, s.owner(ctx))
	return s.scanRecurrence(row.Scan)
}

// ErrRecurrenceConflict reports that a recurrence changed between the caller
// reading it and committing an update or execution.
var ErrRecurrenceConflict = errors.New("recurrence changed concurrently")

func sameRecurrence(a, b domain.Recurrence) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Type == b.Type &&
		a.SourceID == b.SourceID && a.TargetID == b.TargetID &&
		a.Amount == b.Amount && a.Currency == b.Currency &&
		a.Description == b.Description && a.CategoryID == b.CategoryID &&
		a.StartDate.Equal(b.StartDate) && a.NextDate.Equal(b.NextDate) &&
		a.Active == b.Active && a.RepeatType == b.RepeatType &&
		a.RepeatEvery == b.RepeatEvery && a.IntervalDays == b.IntervalDays &&
		a.RepeatUntil.Equal(b.RepeatUntil) && a.RemainingRepetitions == b.RemainingRepetitions
}

// OwnedRecurrence pairs a recurrence with its owner for background runners.
type OwnedRecurrence struct {
	OwnerID    string
	Recurrence domain.Recurrence
}

// ListAllRecurrences returns recurrences across all owners for background
// execution. Callers must scope each execution with store.WithOwner.
func (s *Store) ListAllRecurrences(ctx context.Context) ([]OwnedRecurrence, error) {
	rows, err := s.query(ctx, `SELECT owner_id, `+recurrenceColumns+` FROM recurrences ORDER BY next_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OwnedRecurrence, 0)
	for rows.Next() {
		var ownerID string
		r, err := s.scanRecurrence(func(dest ...any) error {
			return rows.Scan(append([]any{&ownerID}, dest...)...)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, OwnedRecurrence{OwnerID: ownerID, Recurrence: r})
	}
	return out, rows.Err()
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

func (s *Store) updateRecurrenceRow(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	r = normalizeRecurrenceDefaults(r)
	err := s.exec(ctx, `UPDATE recurrences SET name=?,type=?,source_id=?,target_id=?,amount=?,currency=?,description=?,category_id=?,start_date=?,interval_days=?,next_date=?,active=?,repeat_type=?,repeat_every=?,repeat_until=?,remaining_repetitions=? WHERE id=? AND owner_id=?`,
		r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description, nullString(r.CategoryID),
		r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active,
		r.RepeatType, r.RepeatEvery, nullTime(r.RepeatUntil), r.RemainingRepetitions, r.ID, s.owner(ctx))
	return r, err
}

func (s *Store) UpdateRecurrence(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	return s.updateRecurrenceRow(ctx, r)
}

// UpdateRecurrenceIfUnchanged updates a recurrence only when its stored
// schedule still equals expected, preventing a stale API edit from rewinding
// next_date after a concurrent execution advanced it.
func (s *Store) UpdateRecurrenceIfUnchanged(ctx context.Context, r, expected domain.Recurrence) (domain.Recurrence, error) {
	var out domain.Recurrence
	err := s.withTx(ctx, func(tx *Store) error {
		stored, err := tx.getRecurrenceForUpdate(ctx, r.ID)
		if err != nil {
			return err
		}
		if !sameRecurrence(stored, expected) {
			return ErrRecurrenceConflict
		}
		out, err = tx.updateRecurrenceRow(ctx, r)
		return err
	})
	return out, err
}

// ExecuteRecurrence atomically records one recurrence occurrence: it verifies
// the stored recurrence still matches expected, inserts the transaction lines,
// applies account balances, and advances the recurrence schedule in one SQL
// transaction. Concurrent run calls therefore cannot create duplicate
// transactions for the same occurrence.
func (s *Store) ExecuteRecurrence(ctx context.Context, expected, updated domain.Recurrence, lines []domain.Transaction, deltas map[string]decimal.Decimal) error {
	return s.withTx(ctx, func(tx *Store) error {
		stored, err := tx.getRecurrenceForUpdate(ctx, expected.ID)
		if err != nil {
			return err
		}
		if !stored.Active || !sameRecurrence(stored, expected) {
			return ErrRecurrenceConflict
		}
		if err := tx.insertTransactions(ctx, lines); err != nil {
			return err
		}
		if err := tx.applyBalanceDeltas(ctx, deltas); err != nil {
			return err
		}
		_, err = tx.updateRecurrenceRow(ctx, updated)
		return err
	})
}

func (s *Store) DeleteRecurrence(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM recurrences WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}
