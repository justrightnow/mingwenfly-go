package recurrence

import (
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func baseRecurrence(repeatType string, every int, next time.Time) domain.Recurrence {
	return domain.Recurrence{
		Name: "test", Type: domain.TxWithdrawal, SourceID: "a", TargetID: "b",
		Amount: "10.00", Currency: "CNY", RepeatType: repeatType, RepeatEvery: every,
		NextDate: next, Active: true,
	}
}

func TestNextDateRepeatTypes(t *testing.T) {
	from := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		typ   string
		every int
		want  time.Time
	}{
		{RepeatDaily, 3, time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)},
		{RepeatWeekly, 2, time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)},
		{RepeatMonthly, 1, time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)},
		{RepeatMonthly, 3, time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)},
		{RepeatYearly, 1, time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got := NextDate(baseRecurrence(tc.typ, tc.every, from), from)
		if !got.Equal(tc.want) {
			t.Fatalf("%s every %d: got %s want %s", tc.typ, tc.every, got, tc.want)
		}
	}

	leap := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	if got := NextDate(baseRecurrence(RepeatYearly, 1, leap), leap); !got.Equal(time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("leap year clamp: %s", got)
	}
}

func TestNextDateNDaysUsesRepeatEvery(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := NextDate(baseRecurrence(RepeatNDays, 7, from), from); !got.Equal(from.AddDate(0, 0, 7)) {
		t.Fatalf("n_days every 7: got %s", got)
	}
	legacy := baseRecurrence(RepeatNDays, 0, from)
	legacy.IntervalDays = 30
	if got := NextDate(legacy, from); !got.Equal(from.AddDate(0, 0, 30)) {
		t.Fatalf("legacy interval_days 30: got %s", got)
	}
}

func TestAdvanceRemainingAndUntil(t *testing.T) {
	r := baseRecurrence(RepeatMonthly, 1, time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	r.RemainingRepetitions = 2
	next, remaining, active := Advance(r)
	if !next.Equal(time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)) || remaining != 1 || !active {
		t.Fatalf("first advance: %s %d %v", next, remaining, active)
	}
	r.NextDate, r.RemainingRepetitions = next, remaining
	next, remaining, active = Advance(r)
	if !next.Equal(time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC)) || remaining != 0 || active {
		t.Fatalf("second advance: %s %d %v", next, remaining, active)
	}

	limited := baseRecurrence(RepeatDaily, 1, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))
	limited.RepeatUntil = time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)
	next, _, active = Advance(limited)
	if !next.Equal(time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)) || !active {
		t.Fatalf("until advance should stay active: %s %v", next, active)
	}
	limited.NextDate = next
	next, _, active = Advance(limited)
	if active {
		t.Fatalf("recurrence past repeat_until should deactivate (next %s)", next)
	}
	limited.NextDate = next
	if err := CanRun(limited); err == nil {
		t.Fatal("expected CanRun error past repeat_until")
	}
}

func TestValidate(t *testing.T) {
	valid := baseRecurrence(RepeatWeekly, 1, time.Now().UTC())
	if err := Validate(valid); err != nil {
		t.Fatalf("valid recurrence rejected: %v", err)
	}
	self := valid
	self.TargetID = self.SourceID
	if err := Validate(self); err == nil {
		t.Fatal("expected self-transfer error")
	}
	badType := valid
	badType.RepeatType = "fortnightly"
	if err := Validate(badType); err == nil {
		t.Fatal("expected unsupported repeat type error")
	}
	badAmount := valid
	badAmount.Amount = "-5"
	if err := Validate(badAmount); err == nil {
		t.Fatal("expected amount error")
	}
	badUntil := valid
	badUntil.StartDate = time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)
	badUntil.RepeatUntil = time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if err := Validate(badUntil); err == nil {
		t.Fatal("expected repeat_until error")
	}
}
