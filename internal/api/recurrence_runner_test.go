package api

import (
	"context"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

func TestRunDueRecurrencesOnceAcrossOwners(t *testing.T) {
	s, st := newTestServer(t)
	now := time.Now().UTC()
	start := now.AddDate(0, 0, -2)

	owners := []string{"alice", "bob"}
	for _, owner := range owners {
		ownerCtx := store.WithOwner(context.Background(), owner)
		src, err := st.CreateAccount(ownerCtx, domain.Account{Name: owner + "-bank", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
		if err != nil {
			t.Fatal(err)
		}
		target, err := st.CreateAccount(ownerCtx, domain.Account{Name: owner + "-rent", Type: domain.AccountExpense, Currency: "CNY", Active: true})
		if err != nil {
			t.Fatal(err)
		}
		rec := domain.Recurrence{
			Name: owner + " rent", Type: domain.TxWithdrawal, SourceID: src.ID, TargetID: target.ID,
			Amount: "100.00", Currency: "CNY", StartDate: start, NextDate: start,
			Active: true, RepeatType: "daily", RepeatEvery: 1, RemainingRepetitions: 1,
		}
		if _, err := st.CreateRecurrence(ownerCtx, rec); err != nil {
			t.Fatal(err)
		}
	}

	if executed := s.runDueRecurrencesOnce(context.Background(), now); executed != 2 {
		t.Fatalf("executed = %d, want 2", executed)
	}
	// A second run must not create duplicate transactions for exhausted recurrences.
	if executed := s.runDueRecurrencesOnce(context.Background(), now); executed != 0 {
		t.Fatalf("second run executed = %d, want 0", executed)
	}
	for _, owner := range owners {
		ownerCtx := store.WithOwner(context.Background(), owner)
		txs, err := st.ListTransactions(ownerCtx)
		if err != nil {
			t.Fatal(err)
		}
		if len(txs) != 2 {
			t.Fatalf("%s journal lines = %d, want 2", owner, len(txs))
		}
		notes, err := st.ListNotifications(ownerCtx, false, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) == 0 {
			t.Fatalf("%s expected recurrence notification", owner)
		}
		recs, err := st.ListRecurrences(ownerCtx)
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 || recs[0].Active {
			t.Fatalf("%s recurrence should be inactive after one repetition: %+v", owner, recs)
		}
	}
}
