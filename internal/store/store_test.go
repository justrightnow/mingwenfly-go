package store

import (
	"context"
	"testing"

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
