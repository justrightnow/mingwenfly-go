package domain

import "time"

// ImportBatch records one CSV/bill import run and its source provenance.
type ImportBatch struct {
	ID                   string            `json:"id"`
	Source               string            `json:"source"`
	Filename             string            `json:"filename"`
	FileSHA256           string            `json:"file_sha256,omitempty"`
	Mapping              map[string]string `json:"mapping,omitempty"`
	Status               string            `json:"status"`
	TotalRows            int               `json:"total_rows"`
	ImportedTransactions int               `json:"imported_transactions"`
	ImportedJournalLines int               `json:"imported_journal_lines"`
	SkippedDuplicates    int               `json:"skipped_duplicates"`
	SkippedSuspected     int               `json:"skipped_suspected"`
	SkippedRows          int               `json:"skipped_rows"`
	ErrorCount           int               `json:"error_count"`
	Summary              map[string]any    `json:"summary,omitempty"`
	CreatedAt            time.Time         `json:"created_at"`
	CompletedAt          *time.Time        `json:"completed_at,omitempty"`
	Rows                 []ImportRow       `json:"rows,omitempty"`
}

// ImportRow records the outcome of one row in an import batch.
type ImportRow struct {
	ID                 string         `json:"id,omitempty"`
	BatchID            string         `json:"batch_id,omitempty"`
	RowNumber          int            `json:"row_number"`
	Status             string         `json:"status"`
	Raw                map[string]any `json:"raw,omitempty"`
	Parsed             map[string]any `json:"parsed,omitempty"`
	Error              string         `json:"error,omitempty"`
	DedupKind          string         `json:"dedup_kind,omitempty"`
	DedupMessage       string         `json:"dedup_message,omitempty"`
	MatchedGroupID     string         `json:"matched_group_id,omitempty"`
	TransactionGroupID string         `json:"transaction_group_id,omitempty"`
	SkipReason         string         `json:"skip_reason,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
}
