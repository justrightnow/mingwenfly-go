package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/csvio"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

type importSummary struct {
	TotalRows            int              `json:"total_rows"`
	ImportedTransactions int              `json:"imported_transactions"`
	ImportedJournalLines int              `json:"imported_journal_lines"`
	SkippedDuplicates    int              `json:"skipped_duplicates"`
	CreatedCategories    []string         `json:"created_categories"`
	CreatedTags          []string         `json:"created_tags"`
	Errors               []map[string]any `json:"errors"`
}

func transactionFingerprint(typ domain.TransactionType, sourceID, targetID, amount, currency string, date time.Time, description string) string {
	dec, err := decimal.NewFromString(amount)
	if err != nil {
		dec = decimal.Zero
	}
	return strings.Join([]string{
		string(typ), sourceID, targetID, dec.StringFixed(2), strings.ToUpper(currency),
		date.UTC().Format("2006-01-02"), strings.TrimSpace(description),
	}, "|")
}

func (s *Server) importTransactions(w http.ResponseWriter, r *http.Request) {
	payload, err := readBodyLimited(r, 8<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	records, err := csvio.Parse(bytes.NewReader(payload))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ctx := r.Context()
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	tags, err := s.store.ListTags(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	budgets, err := s.store.ListBudgets(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	existing, err := s.store.ListTransactions(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	allowDuplicates := false
	if raw := strings.ToLower(r.URL.Query().Get("allow_duplicates")); raw == "1" || raw == "true" || raw == "yes" {
		allowDuplicates = true
	}

	accountByID := map[string]bool{}
	accountByName := map[string]string{}
	for _, a := range accounts {
		accountByID[a.ID] = true
		accountByName[strings.ToLower(strings.TrimSpace(a.Name))] = a.ID
	}
	categoryByID := map[string]bool{}
	categoryByName := map[string]string{}
	for _, c := range categories {
		categoryByID[c.ID] = true
		categoryByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}
	tagByID := map[string]bool{}
	tagByName := map[string]string{}
	for _, t := range tags {
		tagByID[t.ID] = true
		tagByName[strings.ToLower(strings.TrimSpace(t.Name))] = t.ID
	}
	budgetByID := map[string]bool{}
	budgetByName := map[string]string{}
	for _, b := range budgets {
		budgetByID[b.ID] = true
		budgetByName[strings.ToLower(strings.TrimSpace(b.Name))] = b.ID
	}
	seenFingerprints := map[string]bool{}
	existingExternalIDs := map[string]bool{}
	seenPairs := map[string]bool{}
	for _, tx := range existing {
		if seenPairs[tx.PairKey()] {
			continue
		}
		seenPairs[tx.PairKey()] = true
		seenFingerprints[transactionFingerprint(tx.Type, tx.SourceID, tx.TargetID, tx.Amount.Amount.StringFixed(2), tx.Amount.Currency, tx.Date, tx.Description)] = true
		if tx.ExternalID != "" {
			existingExternalIDs[tx.ExternalID] = true
		}
	}
	resolveAccount := func(value string) (string, error) {
		value = strings.TrimSpace(value)
		if accountByID[value] {
			return value, nil
		}
		if id, ok := accountByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		return "", fmt.Errorf("unknown account %q", value)
	}
	resolveCategory := func(value string, created *[]string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if categoryByID[value] {
			return value, nil
		}
		if id, ok := categoryByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		cat, err := s.store.CreateCategory(ctx, domain.Category{Name: value})
		if err != nil {
			return "", err
		}
		categoryByID[cat.ID] = true
		categoryByName[strings.ToLower(value)] = cat.ID
		*created = append(*created, cat.Name)
		return cat.ID, nil
	}
	resolveTag := func(value string, created *[]string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if tagByID[value] {
			return value, nil
		}
		if id, ok := tagByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		tag, err := s.store.CreateTag(ctx, domain.Tag{Name: value})
		if err != nil {
			return "", err
		}
		tagByID[tag.ID] = true
		tagByName[strings.ToLower(value)] = tag.ID
		*created = append(*created, tag.Name)
		return tag.ID, nil
	}
	resolveBudget := func(value string) (string, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", nil
		}
		if budgetByID[value] {
			return value, nil
		}
		if id, ok := budgetByName[strings.ToLower(value)]; ok {
			return id, nil
		}
		return "", fmt.Errorf("unknown budget %q", value)
	}

	summary := importSummary{
		TotalRows: len(records), CreatedCategories: []string{}, CreatedTags: []string{}, Errors: []map[string]any{},
	}
	for _, rec := range records {
		sourceID, err := resolveAccount(rec.SourceID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		targetID, err := resolveAccount(rec.TargetID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		date, err := recordDateValue(rec.Date)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		typ := domain.TransactionType(rec.Type)
		fingerprint := transactionFingerprint(typ, sourceID, targetID, rec.Amount, rec.Currency, date, rec.Description)
		if !allowDuplicates {
			if seenFingerprints[fingerprint] || (rec.ExternalID != "" && existingExternalIDs[rec.ExternalID]) {
				summary.SkippedDuplicates++
				continue
			}
		}
		categoryID, err := resolveCategory(rec.CategoryID, &summary.CreatedCategories)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		budgetID, err := resolveBudget(rec.BudgetID)
		if err != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": err.Error()})
			continue
		}
		tagIDs := make([]string, 0, len(rec.Tags))
		var tagErr error
		for _, name := range rec.Tags {
			tagID, err := resolveTag(name, &summary.CreatedTags)
			if err != nil {
				tagErr = err
				break
			}
			tagIDs = append(tagIDs, tagID)
		}
		if tagErr != nil {
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": tagErr.Error()})
			continue
		}
		in := createTransactionRequest{
			Type: typ, SourceID: sourceID, TargetID: targetID, Amount: rec.Amount,
			Currency: rec.Currency, Description: rec.Description, Date: date.Format(time.RFC3339),
			CategoryID: categoryID, BudgetID: budgetID, TagIDs: tagIDs, ExternalID: rec.ExternalID,
			Notes: rec.Notes, Cleared: rec.Cleared, Reconciled: rec.Reconciled,
		}
		if _, status, err := s.createTransactionInternal(ctx, in); err != nil {
			msg := err.Error()
			if status == 0 {
				status = http.StatusInternalServerError
			}
			summary.Errors = append(summary.Errors, map[string]any{"row": rec.Row, "error": msg})
			continue
		}
		summary.ImportedTransactions++
		summary.ImportedJournalLines += 2
		seenFingerprints[fingerprint] = true
		if rec.ExternalID != "" {
			existingExternalIDs[rec.ExternalID] = true
		}
	}
	if summary.ImportedTransactions > 0 {
		s.audit(r, "transactions.imported", "transaction_group", "", fmt.Sprintf("%d transactions", summary.ImportedTransactions))
	}
	writeJSON(w, http.StatusCreated, summary)
}

func recordDateValue(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", raw)
}

func (s *Server) exportTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := s.store.ListTransactions(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	txs = filterTransactions(txs, r.URL.Query())
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mingwenfly-transactions.csv"`)
	w.WriteHeader(200)
	_ = csvio.Export(w, txs)
}
