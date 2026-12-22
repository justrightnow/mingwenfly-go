package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

func seedAPIBenchmark(b *testing.B, pairs int) *Server {
	b.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(st.Close)
	if _, err := st.CreateAccount(ctx, domain.Account{ID: "a", Name: "a", Type: domain.AccountAsset, Currency: "CNY", Active: true}); err != nil {
		b.Fatal(err)
	}
	if _, err := st.CreateAccount(ctx, domain.Account{ID: "b", Name: "b", Type: domain.AccountExpense, Currency: "CNY", Active: true}); err != nil {
		b.Fatal(err)
	}
	tag, err := st.CreateTag(ctx, domain.Tag{Name: "t"})
	if err != nil {
		b.Fatal(err)
	}
	txs := make([]domain.Transaction, 0, pairs*2)
	now := time.Now().UTC()
	for i := 0; i < pairs; i++ {
		for side := 0; side < 2; side++ {
			txs = append(txs, domain.Transaction{
				ID: fmt.Sprintf("t-%d-%d", i, side), GroupID: fmt.Sprintf("g-%d", i), PairID: fmt.Sprintf("p-%d", i),
				Type: domain.TxWithdrawal, SourceID: "a", TargetID: "b",
				Amount:      domain.Money{Amount: decimal.NewFromInt(int64(1 + i%100)), Currency: "CNY"},
				Description: fmt.Sprintf("coffee %d", i), Date: now.Add(time.Duration(i) * time.Second), CreatedAt: now, TagIDs: []string{tag.ID},
			})
		}
	}
	if err := st.CreateTransactions(ctx, txs); err != nil {
		b.Fatal(err)
	}
	return New(st)
}

// BenchmarkListTransactionsAPIPage20 measures the paginated transaction list
// endpoint over 10,000 journal lines (5,000 groups).
func BenchmarkListTransactionsAPIPage20(b *testing.B) {
	s := seedAPIBenchmark(b, 5000)
	router := s.Router()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions?limit=20", nil)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 {
			b.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
}
