package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func marshalImportJSON(v any) string {
	if v == nil {
		return "{}"
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func (s *Store) CreateImportBatch(ctx context.Context, b domain.ImportBatch) (domain.ImportBatch, error) {
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	if b.Source == "" {
		b.Source = "csv"
	}
	if b.Status == "" {
		b.Status = "importing"
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now().UTC()
	}
	err := s.exec(ctx, `INSERT INTO import_batches
        (id,owner_id,source,filename,file_sha256,mapping_json,status,total_rows,imported_transactions,imported_journal_lines,skipped_duplicates,skipped_suspected,skipped_rows,error_count,summary_json,created_at,completed_at)
        VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, s.owner(ctx), b.Source, b.Filename, b.FileSHA256, marshalImportJSON(b.Mapping), b.Status,
		b.TotalRows, b.ImportedTransactions, b.ImportedJournalLines, b.SkippedDuplicates, b.SkippedSuspected,
		b.SkippedRows, b.ErrorCount, marshalImportJSON(b.Summary), b.CreatedAt.Format(time.RFC3339Nano), nullTimePtr(b.CompletedAt))
	return b, err
}

func (s *Store) UpdateImportBatch(ctx context.Context, b domain.ImportBatch) error {
	return s.exec(ctx, `UPDATE import_batches SET
        status=?,total_rows=?,imported_transactions=?,imported_journal_lines=?,skipped_duplicates=?,skipped_suspected=?,skipped_rows=?,error_count=?,summary_json=?,completed_at=?
        WHERE id=? AND owner_id=?`,
		b.Status, b.TotalRows, b.ImportedTransactions, b.ImportedJournalLines, b.SkippedDuplicates, b.SkippedSuspected,
		b.SkippedRows, b.ErrorCount, marshalImportJSON(b.Summary), nullTimePtr(b.CompletedAt), b.ID, s.owner(ctx))
}

func (s *Store) GetImportBatch(ctx context.Context, id string) (domain.ImportBatch, error) {
	row := s.queryRow(ctx, `SELECT id,source,filename,file_sha256,mapping_json,status,total_rows,imported_transactions,imported_journal_lines,skipped_duplicates,skipped_suspected,skipped_rows,error_count,summary_json,created_at,completed_at FROM import_batches WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	return scanImportBatch(row)
}

func (s *Store) ListImportBatches(ctx context.Context, limit int) ([]domain.ImportBatch, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.query(ctx, `SELECT id,source,filename,file_sha256,mapping_json,status,total_rows,imported_transactions,imported_journal_lines,skipped_duplicates,skipped_suspected,skipped_rows,error_count,summary_json,created_at,completed_at FROM import_batches WHERE owner_id=? ORDER BY created_at DESC LIMIT ?`, s.owner(ctx), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ImportBatch, 0)
	for rows.Next() {
		b, err := scanImportBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanImportBatch(row rowScanner) (domain.ImportBatch, error) {
	var b domain.ImportBatch
	var mapping, summary, created string
	var completed sql.NullString
	if err := row.Scan(&b.ID, &b.Source, &b.Filename, &b.FileSHA256, &mapping, &b.Status, &b.TotalRows,
		&b.ImportedTransactions, &b.ImportedJournalLines, &b.SkippedDuplicates, &b.SkippedSuspected,
		&b.SkippedRows, &b.ErrorCount, &summary, &created, &completed); err != nil {
		return domain.ImportBatch{}, err
	}
	_ = json.Unmarshal([]byte(mapping), &b.Mapping)
	_ = json.Unmarshal([]byte(summary), &b.Summary)
	b.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if completed.Valid {
		t, _ := time.Parse(time.RFC3339Nano, completed.String)
		b.CompletedAt = &t
	}
	return b, nil
}

func (s *Store) SaveImportRows(ctx context.Context, rows []domain.ImportRow) error {
	if len(rows) == 0 {
		return nil
	}
	return s.withTx(ctx, func(tx *Store) error {
		for _, r := range rows {
			if r.ID == "" {
				r.ID = uuid.NewString()
			}
			if r.CreatedAt.IsZero() {
				r.CreatedAt = time.Now().UTC()
			}
			if err := tx.exec(ctx, `INSERT INTO import_rows
                (id,owner_id,batch_id,row_number,status,raw_json,parsed_json,error,dedup_kind,dedup_message,matched_group_id,transaction_group_id,skip_reason,created_at)
                VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				r.ID, tx.owner(ctx), r.BatchID, r.RowNumber, r.Status, marshalImportJSON(r.Raw), marshalImportJSON(r.Parsed),
				r.Error, r.DedupKind, r.DedupMessage, r.MatchedGroupID, r.TransactionGroupID, r.SkipReason,
				r.CreatedAt.Format(time.RFC3339Nano)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListImportRows(ctx context.Context, batchID string) ([]domain.ImportRow, error) {
	rows, err := s.query(ctx, `SELECT id,batch_id,row_number,status,raw_json,parsed_json,error,dedup_kind,dedup_message,matched_group_id,transaction_group_id,skip_reason,created_at FROM import_rows WHERE batch_id=? AND owner_id=? ORDER BY row_number`, batchID, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ImportRow, 0)
	for rows.Next() {
		var r domain.ImportRow
		var raw, parsed, created string
		if err := rows.Scan(&r.ID, &r.BatchID, &r.RowNumber, &r.Status, &raw, &parsed, &r.Error,
			&r.DedupKind, &r.DedupMessage, &r.MatchedGroupID, &r.TransactionGroupID, &r.SkipReason, &created); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &r.Raw)
		_ = json.Unmarshal([]byte(parsed), &r.Parsed)
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, r)
	}
	return out, rows.Err()
}

// RollbackImportBatch soft-deletes every transaction group created by a batch
// and reverses its balances, then marks the batch as rolled back.
func (s *Store) RollbackImportBatch(ctx context.Context, id string) (int, error) {
	count := 0
	err := s.withTx(ctx, func(tx *Store) error {
		query := `SELECT status FROM import_batches WHERE id=? AND owner_id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var status string
		if err := tx.queryRow(ctx, query, id, tx.owner(ctx)).Scan(&status); err != nil {
			return err
		}
		if status == "rolled_back" {
			return nil
		}
		if status != "completed" && status != "completed_with_errors" {
			return errors.New("only completed imports can be rolled back")
		}
		rows, err := tx.query(ctx, `SELECT transaction_group_id FROM import_rows WHERE batch_id=? AND owner_id=? AND status='imported' AND transaction_group_id<>''`, id, tx.owner(ctx))
		if err != nil {
			return err
		}
		var groups []string
		for rows.Next() {
			var groupID string
			if err := rows.Scan(&groupID); err != nil {
				rows.Close()
				return err
			}
			groups = append(groups, groupID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, groupID := range groups {
			if err := tx.DeleteTransactionGroup(ctx, groupID); err != nil {
				return err
			}
			count++
		}
		if err := tx.exec(ctx, `UPDATE import_rows SET status='rolled_back' WHERE batch_id=? AND owner_id=? AND status='imported'`, id, tx.owner(ctx)); err != nil {
			return err
		}
		if err := tx.exec(ctx, `UPDATE mail_attachments SET status='staged',import_batch_id='',error='' WHERE import_batch_id=? AND owner_id=?`, id, tx.owner(ctx)); err != nil {
			return err
		}
		return tx.exec(ctx, `UPDATE import_batches SET status='rolled_back',completed_at=? WHERE id=? AND owner_id=?`,
			time.Now().UTC().Format(time.RFC3339Nano), id, tx.owner(ctx))
	})
	return count, err
}

func nullTimePtr(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.Format(time.RFC3339Nano)
}
