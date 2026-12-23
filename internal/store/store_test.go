package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func TestBindPostgresPlaceholders(t *testing.T) {
	s := &Store{pg: true}
	cases := []struct {
		name, in, want string
	}{
		{
			name: "numbered placeholders",
			in:   `SELECT * FROM t WHERE a=? AND b=?`,
			want: `SELECT * FROM t WHERE a=$1 AND b=$2`,
		},
		{
			name: "question mark in string literal",
			in:   `SELECT * FROM t WHERE note='what?' AND id=?`,
			want: `SELECT * FROM t WHERE note='what?' AND id=$1`,
		},
		{
			name: "escaped quote in string literal",
			in:   `UPDATE t SET note='it''s ?' WHERE id=?`,
			want: `UPDATE t SET note='it''s ?' WHERE id=$1`,
		},
		{
			name: "question mark in quoted identifier",
			in:   `SELECT "odd?col" FROM t WHERE id=?`,
			want: `SELECT "odd?col" FROM t WHERE id=$1`,
		},
	}
	for _, tc := range cases {
		if got := s.bind(tc.in); got != tc.want {
			t.Errorf("%s: bind(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestBindSQLiteLeavesQueryUnchanged(t *testing.T) {
	s := &Store{}
	q := `SELECT * FROM t WHERE a=?`
	if got := s.bind(q); got != q {
		t.Fatalf("sqlite bind changed query: %q", got)
	}
}

func TestMigrateLegacyRecurrenceInterval(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	st, err := Open(ctx, "sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	insert := func(id string, interval, every int) {
		t.Helper()
		err := st.exec(ctx, `INSERT INTO recurrences(id,owner_id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active,repeat_type,repeat_every,repeat_until,remaining_repetitions) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, "", id, "withdrawal", "a", "b", "10.00", "CNY", "", nil, now, interval, now, 1, "n_days", every, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("one", 30, 1)
	insert("two", 30, 3)
	st.Close()

	reopened, err := Open(ctx, "sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	items, err := reopened.ListRecurrences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"one": 30, "two": 90}
	for _, rec := range items {
		if rec.RepeatEvery != want[rec.ID] || rec.IntervalDays != want[rec.ID] {
			t.Fatalf("recurrence %s: repeat_every=%d interval_days=%d, want %d", rec.ID, rec.RepeatEvery, rec.IntervalDays, want[rec.ID])
		}
	}
}

func TestForOwnerScopesQueriesWithoutContext(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, "sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.ForOwner("u1").CreateAccount(ctx, domain.Account{Name: "wallet", Type: domain.AccountAsset, Currency: "CNY", Active: true}); err != nil {
		t.Fatal(err)
	}
	u1, err := st.ForOwner("u1").ListAccounts(ctx)
	if err != nil || len(u1) != 1 {
		t.Fatalf("u1 accounts = %v, err = %v", u1, err)
	}
	u2, err := st.ForOwner("u2").ListAccounts(ctx)
	if err != nil || len(u2) != 0 {
		t.Fatalf("u2 accounts = %v, err = %v", u2, err)
	}
}
