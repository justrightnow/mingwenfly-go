package csvio

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/importer"
)

// Record is a single import/export row.
type Record struct {
	Row         int      `json:"row,omitempty"`
	Date        string   `json:"date"`
	Type        string   `json:"type"`
	SourceID    string   `json:"source_id"`
	TargetID    string   `json:"target_id"`
	Amount      string   `json:"amount"`
	Currency    string   `json:"currency"`
	Description string   `json:"description"`
	CategoryID  string   `json:"category_id"`
	BudgetID    string   `json:"budget_id,omitempty"`
	Notes       string   `json:"notes,omitempty"`
	ExternalID  string   `json:"external_id,omitempty"`
	Cleared     bool     `json:"cleared,omitempty"`
	Reconciled  bool     `json:"reconciled,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

var exportHeader = []string{
	"date", "type", "source_id", "target_id", "amount", "currency", "description",
	"category_id", "budget_id", "notes", "external_id", "cleared", "reconciled", "tags",
}

// columnAliases maps accepted header names (lowercase) to canonical columns.
// Parse reads CSV rows using the shared importer parser and maps them to the
// legacy Record shape. Production import goes through the import workbench;
// this wrapper keeps csvio callers on the same parsing/validation semantics.
func Parse(r io.Reader) ([]Record, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	res, err := importer.ParseWithOptions(data, importer.Options{})
	if err != nil {
		return nil, err
	}
	if len(res.MissingFields) > 0 {
		return nil, fmt.Errorf("missing required column %q", res.MissingFields[0])
	}
	out := make([]Record, 0, len(res.Rows))
	for _, row := range res.Rows {
		if len(row.Errors) > 0 {
			return nil, fmt.Errorf("row %d: %s", row.RowNumber, row.Errors[0])
		}
		if row.Skip {
			continue
		}
		out = append(out, Record{
			Row:         row.RowNumber,
			Date:        row.Parsed.Date,
			Type:        row.Parsed.Type,
			SourceID:    row.Parsed.SourceAccount,
			TargetID:    row.Parsed.DestinationAccount,
			Amount:      row.Parsed.Amount,
			Currency:    row.Parsed.Currency,
			Description: row.Parsed.Description,
			CategoryID:  row.Parsed.Category,
			BudgetID:    row.Parsed.Budget,
			Notes:       row.Parsed.Notes,
			ExternalID:  row.Parsed.ExternalID,
			Cleared:     row.Parsed.Cleared,
			Reconciled:  row.Parsed.Reconciled,
			Tags:        row.Parsed.Tags,
		})
	}
	return out, nil
}

// Import reads transactions from CSV and emits a mirrored pair of journal lines per row.
// Prefer Parse when resolving accounts/categories by name.
func Import(r io.Reader) ([]domain.Transaction, error) {
	records, err := Parse(r)
	if err != nil {
		return nil, err
	}
	var out []domain.Transaction
	for _, rec := range records {
		typ := domain.TransactionType(rec.Type)
		date, err := importer.ParseDate(rec.Date)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", rec.Row, err)
		}
		money, err := domain.NewMoney(rec.Amount, rec.Currency)
		if err != nil {
			return nil, err
		}
		groupID := uuid.NewString()
		pairID := uuid.NewString()
		for side := 0; side < 2; side++ {
			out = append(out, domain.Transaction{
				ID: uuid.NewString(), GroupID: groupID, PairID: pairID, Type: typ, SourceID: rec.SourceID, TargetID: rec.TargetID,
				Amount: money, Description: rec.Description, Date: date, CategoryID: rec.CategoryID,
				BudgetID: rec.BudgetID, Notes: rec.Notes, ExternalID: rec.ExternalID, Cleared: rec.Cleared, Reconciled: rec.Reconciled,
				TagIDs: rec.Tags, CreatedAt: time.Now().UTC(),
			})
		}
	}
	return out, nil
}

// Export writes one row per transaction group to CSV.
func Export(w io.Writer, txs []domain.Transaction) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(exportHeader); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, tx := range txs {
		key := tx.PairKey()
		if seen[key] {
			continue
		}
		seen[key] = true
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
