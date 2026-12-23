package csvio

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func TestExportDedupesPairs(t *testing.T) {
	line := domain.Transaction{
		ID: "a", GroupID: "g", PairID: "p", Type: domain.TxWithdrawal,
		SourceID: "cash", TargetID: "groceries", Description: "lunch",
		Amount: domain.Money{Amount: decimal.RequireFromString("12.34"), Currency: "CNY"},
		Date:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	mirror := line
	mirror.ID = "b"
	var buf bytes.Buffer
	if err := Export(&buf, []domain.Transaction{line, mirror}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], "12.34") {
		t.Fatalf("unexpected CSV: %s", buf.String())
	}
}
