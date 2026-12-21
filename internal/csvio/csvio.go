package csvio

import (
	"encoding/csv"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// Record is a single import/export row.
type Record struct {
	Date        string `json:"date"`
	Type        string `json:"type"`
	SourceID    string `json:"source_id"`
	TargetID    string `json:"target_id"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	CategoryID  string `json:"category_id"`
}

var header = []string{"date", "type", "source_id", "target_id", "amount", "currency", "description", "category_id"}

// Import reads transactions from CSV.
func Import(r io.Reader) ([]domain.Transaction, error) {
	cr := csv.NewReader(r)
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var out []domain.Transaction
	for i, row := range rows[1:] {
		if len(row) != len(header) {
			return nil, fmt.Errorf("row %d has %d columns, want %d", i+2, len(row), len(header))
		}
		rec := Record{Date: row[0], Type: row[1], SourceID: row[2], TargetID: row[3], Amount: row[4], Currency: row[5], Description: row[6], CategoryID: row[7]}
		typ := domain.TransactionType(rec.Type)
		if !typ.Valid() {
			return nil, fmt.Errorf("row %d: invalid type %q", i+2, rec.Type)
		}
		if _, err := decimal.NewFromString(rec.Amount); err != nil {
			return nil, fmt.Errorf("row %d: invalid amount: %w", i+2, err)
		}
		date, err := time.Parse(time.RFC3339, rec.Date)
		if err != nil {
			date, err = time.Parse("2006-01-02", rec.Date)
			if err != nil {
				return nil, fmt.Errorf("row %d: invalid date: %w", i+2, err)
			}
		}
		money, err := domain.NewMoney(rec.Amount, rec.Currency)
		if err != nil {
			return nil, err
		}
		groupID := uuid.NewString()
		for side := 0; side < 2; side++ {
			out = append(out, domain.Transaction{
				ID: uuid.NewString(), GroupID: groupID, Type: typ, SourceID: rec.SourceID, TargetID: rec.TargetID,
				Amount: money, Description: rec.Description, Date: date, CategoryID: rec.CategoryID, CreatedAt: time.Now().UTC(),
			})
		}
	}
	return out, nil
}

// Export writes transactions to CSV.
func Export(w io.Writer, txs []domain.Transaction) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, tx := range txs {
		row := []string{
			tx.Date.Format(time.RFC3339), string(tx.Type), tx.SourceID, tx.TargetID,
			tx.Amount.String(), tx.Amount.Currency, tx.Description, tx.CategoryID,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ParseAmount is useful for tests and CLI tooling.
func ParseAmount(s string) (decimal.Decimal, error) {
	return decimal.NewFromString(s)
}
