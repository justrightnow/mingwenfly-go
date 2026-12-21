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
