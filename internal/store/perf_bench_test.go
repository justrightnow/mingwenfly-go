package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func seedBenchmarkStore(b *testing.B, pairs int) (*Store, context.Context) {
	b.Helper()
	ctx := context.Background()
	st, err := Open(ctx, "sqlite", ":memory:")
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
	tags := make([]string, 2)
	for i := range tags {
		tag, err := st.CreateTag(ctx, domain.Tag{Name: fmt.Sprintf("tag-%d", i)})
		if err != nil {
			b.Fatal(err)
		}
		tags[i] = tag.ID
	}
	txs := make([]domain.Transaction, 0, pairs*2)
	now := time.Now().UTC()
	for i := 0; i < pairs; i++ {
		group := fmt.Sprintf("g-%d", i)
		pairID := fmt.Sprintf("p-%d", i)
		for side := 0; side < 2; side++ {
			txs = append(txs, domain.Transaction{
				ID: fmt.Sprintf("t-%d-%d", i, side), GroupID: group, PairID: pairID,
				Type: domain.TxWithdrawal, SourceID: "a", TargetID: "b",
				Amount:      domain.Money{Amount: decimal.NewFromInt(10), Currency: "CNY"},
				Description: "coffee", Date: now, CreatedAt: now, TagIDs: tags,
			})
		}
	}
	if err := st.CreateTransactions(ctx, txs); err != nil {
		b.Fatal(err)
	}
	return st, ctx
}

func BenchmarkListTransactions500Pairs(b *testing.B) {
	st, ctx := seedBenchmarkStore(b, 500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		txs, err := st.ListTransactions(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(txs) != 1000 {
			b.Fatalf("got %d transactions", len(txs))
		}
	}
}

func BenchmarkListTransactionsFullScan5000Pairs(b *testing.B) {
	st, ctx := seedBenchmarkStore(b, 5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		txs, err := st.ListTransactions(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(txs) != 10000 {
			b.Fatalf("got %d transactions", len(txs))
		}
	}
}

func BenchmarkListTransactionsPage20of5000Pairs(b *testing.B) {
	st, ctx := seedBenchmarkStore(b, 5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		txs, total, err := st.ListTransactionsPage(ctx, TransactionListOptions{Limit: 20})
		if err != nil {
			b.Fatal(err)
		}
		if len(txs) != 20 || total != 10000 {
			b.Fatalf("got %d rows, total %d", len(txs), total)
		}
	}
}

func BenchmarkUpdateTransactionPair5000Pairs(b *testing.B) {
	st, ctx := seedBenchmarkStore(b, 5000)
	line, err := st.GetTransaction(ctx, "t-2500-0")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		count, err := st.UpdateTransactionPair(ctx, line.GroupID, line.PairKey(), line, true)
		if err != nil {
			b.Fatal(err)
		}
		if count != 2 {
			b.Fatalf("updated %d lines", count)
		}
	}
}

func BenchmarkDeleteRestore5000Pairs(b *testing.B) {
	st, ctx := seedBenchmarkStore(b, 5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := st.DeleteTransaction(ctx, "t-2500-0"); err != nil {
			b.Fatal(err)
		}
		if err := st.RestoreTransaction(ctx, "t-2500-0"); err != nil {
			b.Fatal(err)
		}
	}
}
