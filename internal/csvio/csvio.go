// Package csvio writes transaction exports in the Firefly-style CSV format.
// Parsing and imports live in internal/importer and the import workbench.
package csvio

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

var exportHeader = []string{
	"date", "type", "source_id", "target_id", "amount", "currency", "description",
	"category_id", "budget_id", "notes", "external_id", "cleared", "reconciled", "tags",
}

// Export writes one row per transaction group to CSV.
func Export(w io.Writer, txs []domain.Transaction) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(exportHeader); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, tx := range txs {
		if seen[tx.PairID] {
			continue
		}
		seen[tx.PairID] = true
		row := []string{
			tx.Date.Format(time.RFC3339), string(tx.Type), tx.SourceID, tx.TargetID,
			tx.Amount.String(), tx.Amount.Currency, tx.Description, tx.CategoryID,
			tx.BudgetID, tx.Notes, tx.ExternalID, strconv.FormatBool(tx.Cleared), strconv.FormatBool(tx.Reconciled), strings.Join(tx.TagIDs, ","),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
