package store

import "testing"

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
