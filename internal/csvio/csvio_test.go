package csvio

import (
	"bytes"
	"strings"
	"testing"
)

func TestImportExportRoundTrip(t *testing.T) {
	input := `date,type,source_id,target_id,amount,currency,description,category_id
2026-01-01,withdrawal,cash,groceries,12.34,CNY,lunch,cat1
`
	txs, err := Import(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("want 2 journal lines, got %d", len(txs))
	}
	var buf bytes.Buffer
	if err := Export(&buf, txs[:1]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "12.34") {
		t.Fatalf("unexpected CSV: %s", buf.String())
	}
}

func TestParseFlexibleFireflyHeaders(t *testing.T) {
	input := "\ufeffType,Date,Description,Amount,Currency Code,Source Account,Destination Account,Category,Tags,Budget,Notes,External ID,Cleared\n" +
		"withdrawal,2026-01-05,coffee,\"1,200.50\",cny,Bank,Expense,Dining,food;work,,morning,ext-1,yes\n" +
		"deposit,2026-01-06,salary,-3000,,Bank,Revenue,Income,salary,,,ext-2,false\n"
	records, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	first := records[0]
	if first.Type != "withdrawal" || first.Date != "2026-01-05" || first.Amount != "1200.5" || first.Currency != "CNY" ||
		first.SourceID != "Bank" || first.TargetID != "Expense" || first.CategoryID != "Dining" ||
		first.BudgetID != "" || first.Notes != "morning" || first.ExternalID != "ext-1" || !first.Cleared {
		t.Fatalf("unexpected first record: %+v", first)
	}
	if len(first.Tags) != 2 || first.Tags[0] != "food" || first.Tags[1] != "work" {
		t.Fatalf("unexpected tags: %v", first.Tags)
	}
	second := records[1]
	if second.Type != "deposit" || second.Amount != "3000" || second.Currency != "CNY" || second.Cleared {
		t.Fatalf("unexpected second record: %+v", second)
	}
}

func TestParseClearedAndReconciledIndependently(t *testing.T) {
	input := "date,type,source_id,target_id,amount,currency,cleared,reconciled\n" +
		"2026-01-01,withdrawal,bank,expense,10,CNY,true,true\n" +
		"2026-01-02,withdrawal,bank,expense,20,CNY,false,true\n"
	records, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if !records[0].Cleared || !records[0].Reconciled {
		t.Fatalf("first record flags: cleared=%v reconciled=%v", records[0].Cleared, records[0].Reconciled)
	}
	if records[1].Cleared || !records[1].Reconciled {
		t.Fatalf("second record flags: cleared=%v reconciled=%v", records[1].Cleared, records[1].Reconciled)
	}
}

func TestParseMissingRequiredColumn(t *testing.T) {
	_, err := Parse(strings.NewReader("date,amount\n2026-01-01,10\n"))
	if err == nil {
		t.Fatal("expected missing column error")
	}
}

func TestExportDedupesGroupsAndReimports(t *testing.T) {
	txs, err := Import(strings.NewReader("date,type,source_id,target_id,amount,currency,description,category_id\n2026-01-01,withdrawal,cash,groceries,12.34,CNY,lunch,cat1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("want 2 journal lines, got %d", len(txs))
	}
	var buf bytes.Buffer
	if err := Export(&buf, txs); err != nil {
		t.Fatal(err)
	}
	records, err := Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].SourceID != "cash" || records[0].CategoryID != "cat1" {
		t.Fatalf("round-trip records: %+v", records)
	}
}
