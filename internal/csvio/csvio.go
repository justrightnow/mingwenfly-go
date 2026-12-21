package csvio

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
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
var columnAliases = map[string]string{
	"date":                   "date",
	"date_transaction":       "date",
	"transaction_date":       "date",
	"tx_date":                "date",
	"type":                   "type",
	"transaction_type":       "type",
	"source_id":              "source_id",
	"source":                 "source_id",
	"source_account_id":      "source_id",
	"source_account":         "source_id",
	"from_account_id":        "source_id",
	"from_account":           "source_id",
	"account_from":           "source_id",
	"target_id":              "target_id",
	"target":                 "target_id",
	"target_account_id":      "target_id",
	"target_account":         "target_id",
	"to_account_id":          "target_id",
	"to_account":             "target_id",
	"destination_account_id": "target_id",
	"destination_account":    "target_id",
	"account_to":             "target_id",
	"amount":                 "amount",
	"amount_numeric":         "amount",
	"amount_num":             "amount",
	"currency":               "currency",
	"currency_code":          "currency",
	"description":            "description",
	"category_id":            "category_id",
	"category":               "category_id",
	"category_name":          "category_id",
	"budget_id":              "budget_id",
	"budget":                 "budget_id",
	"budget_name":            "budget_id",
	"notes":                  "notes",
	"note":                   "notes",
	"external_id":            "external_id",
	"externalid":             "external_id",
	"cleared":                "cleared",
	"reconciled":             "cleared",
	"tags":                   "tags",
	"tag":                    "tags",
	"tag_names":              "tags",
}

func normalizeHeader(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func normalizeType(raw string) (domain.TransactionType, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "withdrawal", "expense", "debit", "withdraw":
		return domain.TxWithdrawal, nil
	case "deposit", "revenue", "income", "credit":
		return domain.TxDeposit, nil
	case "transfer":
		return domain.TxTransfer, nil
	case "opening_balance", "opening", "opening balance":
		return domain.TxOpening, nil
	case "reconciliation", "reconcile":
		return domain.TxReconciliation, nil
	default:
		return "", fmt.Errorf("invalid type %q", raw)
	}
}

func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "y", "cleared", "reconciled":
		return true
	default:
		return false
	}
}

func splitTags(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '|'
	})
	seen := map[string]bool{}
	var out []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || seen[strings.ToLower(part)] {
			continue
		}
		seen[strings.ToLower(part)] = true
		out = append(out, part)
	}
	return out
}

// Parse reads CSV rows using flexible, Firefly III style headers.
func Parse(r io.Reader) ([]Record, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	index := map[string]int{}
	for i, cell := range rows[0] {
		name := normalizeHeader(cell)
		if canonical, ok := columnAliases[name]; ok {
			if _, exists := index[canonical]; !exists {
				index[canonical] = i
			}
		}
	}
	for _, required := range []string{"date", "amount", "source_id", "target_id"} {
		if _, ok := index[required]; !ok {
			return nil, fmt.Errorf("missing required column %q (accepted headers include date, type, source_account/from_account, destination_account/to_account, amount, currency_code, description, category, tags)", required)
		}
	}
	get := func(row []string, column string) string {
		i, ok := index[column]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	var out []Record
	for i, row := range rows[1:] {
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		line := i + 2
		rec := Record{Row: line}
		rec.Date = get(row, "date")
		rec.Type = get(row, "type")
		rec.SourceID = get(row, "source_id")
		rec.TargetID = get(row, "target_id")
		rec.Amount = get(row, "amount")
		rec.Currency = strings.ToUpper(get(row, "currency"))
		rec.Description = get(row, "description")
		rec.CategoryID = get(row, "category_id")
		rec.BudgetID = get(row, "budget_id")
		rec.Notes = get(row, "notes")
		rec.ExternalID = get(row, "external_id")
		rec.Cleared = parseBool(get(row, "cleared"))
		rec.Reconciled = parseBool(get(row, "reconciled"))
		rec.Tags = splitTags(get(row, "tags"))

		typ, err := normalizeType(rec.Type)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", line, err)
		}
		rec.Type = string(typ)
		rec.Amount = strings.ReplaceAll(strings.ReplaceAll(rec.Amount, ",", ""), " ", "")
		if rec.Amount == "" {
			return nil, fmt.Errorf("row %d: amount is required", line)
		}
		amount, err := decimal.NewFromString(rec.Amount)
		if err != nil {
			return nil, fmt.Errorf("row %d: invalid amount: %w", line, err)
		}
		amount = amount.Abs()
		if !amount.IsPositive() {
			return nil, fmt.Errorf("row %d: amount must be positive", line)
		}
		rec.Amount = amount.String()
		if rec.Currency == "" {
			rec.Currency = "CNY"
		}
		if _, err := time.Parse(time.RFC3339, rec.Date); err != nil {
			if _, err := time.Parse("2006-01-02", rec.Date); err != nil {
				return nil, fmt.Errorf("row %d: invalid date %q: use YYYY-MM-DD or RFC3339", line, rec.Date)
			}
		}
		if rec.SourceID == "" || rec.TargetID == "" {
			return nil, fmt.Errorf("row %d: source and target accounts are required", line)
		}
		if rec.SourceID == rec.TargetID {
			return nil, fmt.Errorf("row %d: source and target accounts must be different", line)
		}
		out = append(out, rec)
	}
	return out, nil
}

func recordDate(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", raw)
}

// Import reads transactions from CSV and emits two journal lines per row.
// Prefer Parse when resolving accounts/categories by name.
func Import(r io.Reader) ([]domain.Transaction, error) {
	records, err := Parse(r)
	if err != nil {
		return nil, err
	}
	var out []domain.Transaction
	for _, rec := range records {
		typ := domain.TransactionType(rec.Type)
		date, err := recordDate(rec.Date)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", rec.Row, err)
		}
		money, err := domain.NewMoney(rec.Amount, rec.Currency)
		if err != nil {
			return nil, err
		}
		groupID := uuid.NewString()
		for side := 0; side < 2; side++ {
			out = append(out, domain.Transaction{
				ID: uuid.NewString(), GroupID: groupID, Type: typ, SourceID: rec.SourceID, TargetID: rec.TargetID,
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
		if tx.GroupID != "" {
			if seen[tx.GroupID] {
				continue
			}
			seen[tx.GroupID] = true
		}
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

// ParseAmount is useful for tests and CLI tooling.
func ParseAmount(s string) (decimal.Decimal, error) {
	return decimal.NewFromString(s)
}
