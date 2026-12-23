package api

import (
	"fmt"
	"net/http"

	"github.com/justrightnow/mingwenfly-go/internal/csvio"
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

// importTransactions is the legacy adapter for POST /transactions/import. It
// delegates parsing, duplicate detection and persistence to the same import
// workbench pipeline used by /imports, then maps the batch to the legacy
// response shape.
func (s *Server) importTransactions(w http.ResponseWriter, r *http.Request) {
	payload, err := readBodyLimited(r, 8<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	upload := importUpload{Filename: "import.csv", Data: payload}
	opts := importCommitOptions{
		AllowDuplicates: parseFormBool(r.URL.Query().Get("allow_duplicates")),
		Source:          "legacy",
	}
	batch, err := s.commitImportData(r.Context(), upload, opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	summary := importSummary{
		TotalRows:            batch.TotalRows,
		ImportedTransactions: batch.ImportedTransactions,
		ImportedJournalLines: batch.ImportedJournalLines,
		SkippedDuplicates:    batch.SkippedDuplicates,
		CreatedCategories:    []string{},
		CreatedTags:          []string{},
		Errors:               []map[string]any{},
	}
	if values, ok := batch.Summary["created_categories"].([]string); ok {
		summary.CreatedCategories = values
	}
	if values, ok := batch.Summary["created_tags"].([]string); ok {
		summary.CreatedTags = values
	}
	rows, err := s.store.ListImportRows(r.Context(), batch.ID)
	if err == nil {
		for _, row := range rows {
			if row.Status == "error" {
				summary.Errors = append(summary.Errors, map[string]any{"row": row.RowNumber, "error": row.Error})
			}
		}
	}
	if summary.ImportedTransactions > 0 {
		s.audit(r, "transactions.imported", "transaction_group", "", fmt.Sprintf("%d transactions", summary.ImportedTransactions))
	}
	writeJSON(w, http.StatusCreated, summary)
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
