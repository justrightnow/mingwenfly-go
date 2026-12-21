package ledger

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func account(id, typ, initial, balance string) domain.Account {
	return domain.Account{
		ID: id, Name: id, Type: domain.AccountType(typ), Currency: "CNY",
		InitialBalance: initial, Balance: balance, IncludeNetWorth: true, Active: true,
	}
}

func money(amount string) domain.Money {
	return domain.Money{Amount: decimal.RequireFromString(amount), Currency: "CNY"}
}

func pair(group, typ, source, target, amount string) []domain.Transaction {
	tx := domain.Transaction{
		ID: group + "-1", GroupID: group, Type: domain.TransactionType(typ),
		SourceID: source, TargetID: target, Amount: money(amount), Date: time.Now().UTC(),
	}
	second := tx
	second.ID = group + "-2"
	return []domain.Transaction{tx, second}
}

func TestCheckValidLedger(t *testing.T) {
	accounts := []domain.Account{
		account("wallet", "asset", "100.00", "80.00"),
		account("shop", "expense", "0.00", "20.00"),
	}
	txs := append(pair("g1", "withdrawal", "wallet", "shop", "20.00"))
	res := Check(accounts, txs)
	if !res.OK {
		t.Fatalf("expected valid ledger, got issues: %+v", res.Issues)
	}
	if res.CheckedGroups != 1 || res.CheckedTransactions != 2 || res.CheckedAccounts != 2 {
		t.Fatalf("unexpected counts: %+v", res)
	}
}

func TestCheckDetectsBalanceMismatch(t *testing.T) {
	accounts := []domain.Account{
		account("wallet", "asset", "100.00", "75.00"),
		account("shop", "expense", "0.00", "20.00"),
	}
	txs := pair("g1", "withdrawal", "wallet", "shop", "20.00")
	res := Check(accounts, txs)
	if res.OK {
		t.Fatal("expected balance mismatch")
	}
	if len(res.Issues) != 1 || res.Issues[0].Code != "balance_mismatch" {
		t.Fatalf("unexpected issues: %+v", res.Issues)
	}
	if res.Issues[0].Expected != "80.00" || res.Issues[0].Actual != "75.00" {
		t.Fatalf("unexpected mismatch details: %+v", res.Issues[0])
	}
}

func TestCheckDetectsSelfTransferAndInconsistentGroup(t *testing.T) {
	accounts := []domain.Account{account("wallet", "asset", "0.00", "0.00")}
	txs := pair("g1", "withdrawal", "wallet", "wallet", "10.00")
	res := Check(accounts, txs)
	if res.OK {
		t.Fatal("expected issues")
	}
	codes := map[string]bool{}
	for _, issue := range res.Issues {
		codes[issue.Code] = true
	}
	if !codes["self_transfer"] {
		t.Fatalf("expected self_transfer issue: %+v", res.Issues)
	}

	accounts = []domain.Account{
		account("wallet", "asset", "100.00", "90.00"),
		account("shop", "expense", "0.00", "10.00"),
	}
	txs = pair("g1", "withdrawal", "wallet", "shop", "10.00")
	txs[1].Amount = money("11.00")
	res = Check(accounts, txs)
	found := false
	for _, issue := range res.Issues {
		if issue.Code == "inconsistent_group" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected inconsistent_group issue: %+v", res.Issues)
	}
}

func TestValidateMovement(t *testing.T) {
	src := domain.Account{ID: "a", Currency: "CNY"}
	dst := domain.Account{ID: "b", Currency: "CNY"}
	if err := ValidateMovement(domain.TxWithdrawal, src, dst, decimal.NewFromInt(5), "CNY"); err != nil {
		t.Fatalf("valid movement rejected: %v", err)
	}
	if err := ValidateMovement(domain.TxWithdrawal, src, dst, decimal.NewFromInt(-5), "CNY"); err == nil {
		t.Fatal("negative amount should be rejected")
	}
	if err := ValidateMovement(domain.TxWithdrawal, src, src, decimal.NewFromInt(5), "CNY"); err == nil {
		t.Fatal("self transfer should be rejected")
	}
	if err := ValidateMovement(domain.TxReconciliation, src, dst, decimal.NewFromInt(5), "USD"); err == nil {
		t.Fatal("currency mismatch should be rejected")
	}
}
