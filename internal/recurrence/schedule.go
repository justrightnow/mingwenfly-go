// Package recurrence implements scheduling rules for recurring transactions.
package recurrence

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// Repeat types supported by recurring transactions.
const (
	RepeatDaily   = "daily"
	RepeatWeekly  = "weekly"
	RepeatMonthly = "monthly"
	RepeatYearly  = "yearly"
	RepeatNDays   = "n_days"
)

var repeatTypes = []string{RepeatDaily, RepeatWeekly, RepeatMonthly, RepeatYearly, RepeatNDays}

// Normalize applies defaults to a recurrence. RepeatEvery is authoritative for
// n_days; IntervalDays is kept as a legacy mirror for older clients/schemas.
func Normalize(r domain.Recurrence) domain.Recurrence {
	r.RepeatType = strings.ToLower(strings.TrimSpace(r.RepeatType))
	if r.RepeatType == "" {
		r.RepeatType = RepeatNDays
	}
	if r.RepeatEvery <= 0 {
		if r.RepeatType == RepeatNDays && r.IntervalDays > 0 {
			r.RepeatEvery = r.IntervalDays
		} else {
			r.RepeatEvery = 1
		}
	}
	if r.RepeatType == RepeatNDays {
		r.IntervalDays = r.RepeatEvery
	} else if r.IntervalDays <= 0 {
		r.IntervalDays = 1
	}
	return r
}

// Validate checks a recurrence definition.
func Validate(r domain.Recurrence) error {
	r = Normalize(r)
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	if !r.Type.Valid() {
		return errors.New("invalid transaction type")
	}
	if r.SourceID == "" || r.TargetID == "" {
		return errors.New("source_id and target_id are required")
	}
	if r.SourceID == r.TargetID {
		return errors.New("source_id and target_id must be different")
	}
	amount, err := decimal.NewFromString(r.Amount)
	if err != nil || !amount.IsPositive() {
		return errors.New("amount must be a positive decimal")
	}
	if strings.TrimSpace(r.Currency) == "" {
		return errors.New("currency is required")
	}
	valid := false
	for _, typ := range repeatTypes {
		if typ == r.RepeatType {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("unsupported repeat_type %q", r.RepeatType)
	}
	if r.RemainingRepetitions < 0 {
		return errors.New("remaining_repetitions must not be negative")
	}
	if !r.RepeatUntil.IsZero() && !r.StartDate.IsZero() && r.RepeatUntil.Before(r.StartDate) {
		return errors.New("repeat_until must not be before start_date")
	}
	return nil
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func addMonthsClamped(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	target := first.AddDate(0, months, 0)
	last := daysInMonth(target.Year(), target.Month())
	if d > last {
		d = last
	}
	return time.Date(target.Year(), target.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func addYearsClamped(t time.Time, years int) time.Time {
	y, m, d := t.Date()
	targetYear := y + years
	last := daysInMonth(targetYear, m)
	if d > last {
		d = last
	}
	return time.Date(targetYear, m, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// NextDate returns the date after from according to the recurrence schedule.
func NextDate(r domain.Recurrence, from time.Time) time.Time {
	r = Normalize(r)
	every := r.RepeatEvery
	switch r.RepeatType {
	case RepeatDaily:
		return from.AddDate(0, 0, every)
	case RepeatWeekly:
		return from.AddDate(0, 0, 7*every)
	case RepeatMonthly:
		return addMonthsClamped(from, every)
	case RepeatYearly:
		return addYearsClamped(from, every)
	default:
		return from.AddDate(0, 0, every)
	}
}

// Advance returns the next date, remaining repetitions and active flag after
// executing one occurrence. RemainingRepetitions == 0 means unlimited.
func Advance(r domain.Recurrence) (time.Time, int, bool) {
	next := NextDate(r, r.NextDate)
	remaining := r.RemainingRepetitions
	active := r.Active
	if remaining > 0 {
		remaining--
		if remaining == 0 {
			active = false
		}
	}
	if !r.RepeatUntil.IsZero() && next.After(r.RepeatUntil) {
		active = false
	}
	return next, remaining, active
}

// CanRun reports whether the recurrence is active and has not passed its end date.
func CanRun(r domain.Recurrence) error {
	if !r.Active {
		return errors.New("recurrence is not active")
	}
	if !r.RepeatUntil.IsZero() && r.NextDate.After(r.RepeatUntil) {
		return errors.New("recurrence has passed repeat_until")
	}
	return nil
}
