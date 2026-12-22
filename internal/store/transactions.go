package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Store) insertTransactions(ctx context.Context, txs []domain.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	for _, tx := range txs {
		if err := s.exec(ctx, `INSERT INTO transactions
            (id,owner_id,group_id,pair_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			tx.ID, s.owner(ctx), tx.GroupID, tx.PairID, string(tx.Type), tx.SourceID, tx.TargetID, tx.Amount.String(), tx.Amount.Currency,
			tx.Description, tx.Date.Format(time.RFC3339), nullString(tx.CategoryID), nullString(tx.BudgetID),
			nullString(tx.ExternalID), tx.Notes, nullString(tx.PiggyBankID), tx.Cleared, tx.Reconciled, nullString(tx.RecurrenceID),
			tx.CreatedAt.Format(time.RFC3339Nano), nullString(tx.UpdatedAt.Format(time.RFC3339Nano)), nil); err != nil {
			return err
		}
		for _, tagID := range tx.TagIDs {
			if err := s.exec(ctx, `INSERT INTO transaction_tags(transaction_id,tag_id) VALUES (?,?) ON CONFLICT DO NOTHING`, tx.ID, tagID); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateTransactions inserts journal lines in one SQL transaction.
func (s *Store) CreateTransactions(ctx context.Context, txs []domain.Transaction) error {
	return s.withTx(ctx, func(tx *Store) error {
		return tx.insertTransactions(ctx, txs)
	})
}

// CreateTransactionsWithBalances inserts journal lines and applies their
// account balance deltas atomically. Either both journal and balances change
// or neither does.
func (s *Store) CreateTransactionsWithBalances(ctx context.Context, txs []domain.Transaction, deltas map[string]decimal.Decimal) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.insertTransactions(ctx, txs); err != nil {
			return err
		}
		return tx.applyBalanceDeltas(ctx, deltas)
	})
}

func (s *Store) GetTransaction(ctx context.Context, id string) (domain.Transaction, error) {
	var tx domain.Transaction
	var typ, amount, currency, date, created string
	var category, budget, externalID, piggyBankID, recurrenceID, updated, deleted sql.NullString
	var notes string
	var cleared, reconciled int
	err := s.queryRow(ctx, `SELECT id,group_id,pair_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&tx.ID, &tx.GroupID, &tx.PairID, &typ, &tx.SourceID, &tx.TargetID, &amount, &currency, &tx.Description, &date, &category, &budget, &externalID, &notes, &piggyBankID, &cleared, &reconciled, &recurrenceID, &created, &updated, &deleted)
	if err != nil {
		return domain.Transaction{}, err
	}
	tx.Type = domain.TransactionType(typ)
	tx.Amount, err = domain.NewMoney(amount, currency)
	if err != nil {
		return domain.Transaction{}, err
	}
	tx.Date, _ = time.Parse(time.RFC3339, date)
	tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	tx.CategoryID = category.String
	tx.BudgetID = budget.String
	tx.ExternalID = externalID.String
	tx.Notes = notes
	tx.PiggyBankID = piggyBankID.String
	tx.Cleared = cleared != 0
	tx.Reconciled = reconciled != 0
	tx.RecurrenceID = recurrenceID.String
	tx.Deleted = deleted.Valid
	if updated.Valid {
		tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated.String)
	}
	tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var tagID string
		if err := tagRows.Scan(&tagID); err != nil {
			return domain.Transaction{}, err
		}
		tx.TagIDs = append(tx.TagIDs, tagID)
	}
	return tx, tagRows.Err()
}

func uniquePairLines(lines []domain.Transaction) []domain.Transaction {
	seen := make(map[string]bool, len(lines)/2)
	out := make([]domain.Transaction, 0, len(lines)/2)
	for _, line := range lines {
		key := line.PairKey()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	return out
}

// pairDeltas returns the balance deltas for one movement pair. sign=+1 is the
// creation/restore direction; sign=-1 reverses an active pair (soft delete).
func pairDeltas(line domain.Transaction, sign int) (map[string]decimal.Decimal, bool) {
	var sourceDelta, targetDelta decimal.Decimal
	switch line.Type {
	case domain.TxWithdrawal, domain.TxTransfer, domain.TxReconciliation:
		sourceDelta, targetDelta = line.Amount.Amount.Neg(), line.Amount.Amount
	case domain.TxDeposit, domain.TxOpening:
		sourceDelta, targetDelta = line.Amount.Amount, line.Amount.Amount.Neg()
	default:
		return nil, false
	}
	if sign < 0 {
		sourceDelta, targetDelta = sourceDelta.Neg(), targetDelta.Neg()
	}
	return map[string]decimal.Decimal{
		line.SourceID: sourceDelta,
		line.TargetID: targetDelta,
	}, true
}

func addDeltas(dst map[string]decimal.Decimal, src map[string]decimal.Decimal) {
	for id, delta := range src {
		dst[id] = dst[id].Add(delta)
	}
}

func (s *Store) DeleteTransaction(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		row, err := tx.GetTransaction(ctx, id)
		if err != nil {
			return err
		}
		lines, err := tx.queryTransactions(ctx, `group_id=? AND owner_id=? AND deleted_at IS NULL`, row.GroupID, s.owner(ctx))
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return nil
		}
		return tx.softDeleteLines(ctx, row.GroupID, lines)
	})
}

// DeleteTransactionGroup soft-deletes all active lines in a transaction group.
// It is used by import rollback and shares the same balance reversal rules as
// DeleteTransaction.
func (s *Store) DeleteTransactionGroup(ctx context.Context, groupID string) error {
	return s.withTx(ctx, func(tx *Store) error {
		lines, err := tx.queryTransactions(ctx, `group_id=? AND owner_id=? AND deleted_at IS NULL`, groupID, s.owner(ctx))
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return nil
		}
		return tx.softDeleteLines(ctx, groupID, lines)
	})
}

func (s *Store) softDeleteLines(ctx context.Context, groupID string, lines []domain.Transaction) error {
	deletedAt := time.Now().UTC().Format(time.RFC3339Nano)
	// Soft-delete the whole group (including all splits) and reverse each
	// movement pair once in the same transaction.
	if err := s.exec(ctx, `UPDATE transactions SET deleted_at=?,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NULL`, deletedAt, deletedAt, groupID, s.owner(ctx)); err != nil {
		return err
	}
	deltas := make(map[string]decimal.Decimal, len(lines))
	for _, line := range uniquePairLines(lines) {
		if d, ok := pairDeltas(line, -1); ok {
			addDeltas(deltas, d)
		}
	}
	return s.applyBalanceDeltas(ctx, deltas)
}

// txRow mirrors one transactions row while scanning.
type txRow struct {
	id, groupID, pairID, typ, sourceID, targetID, amount, currency, description, date, created string
	category, budget, externalID, piggyBankID, recurrenceID, updated, deleted                  sql.NullString
	notes                                                                                      string
	cleared, reconciled                                                                        int
}

const txSelectColumns = `id,group_id,pair_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at`

// queryTransactions loads transactions matching where (using the unqualified
// columns of transactions) and attaches all tags in one additional query
// instead of one query per row.
func (s *Store) queryTransactions(ctx context.Context, where string, args ...any) ([]domain.Transaction, error) {
	return s.queryTransactionsSQL(ctx, where, args, `tx_date DESC, created_at DESC`, 0, 0)
}

func (s *Store) queryTransactionsSQL(ctx context.Context, where string, args []any, orderBy string, limit, offset int) ([]domain.Transaction, error) {
	query := `SELECT ` + txSelectColumns + ` FROM transactions WHERE ` + where + ` ORDER BY ` + orderBy
	queryArgs := append([]any(nil), args...)
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		queryArgs = append(queryArgs, limit, offset)
	} else if offset > 0 {
		if s.pg {
			query += ` OFFSET ?`
		} else {
			query += ` LIMIT -1 OFFSET ?`
		}
		queryArgs = append(queryArgs, offset)
	}
	rows, err := s.query(ctx, query, queryArgs...)
	if err != nil {
		return nil, err
	}
	var raw []txRow
	for rows.Next() {
		var r txRow
		if err := rows.Scan(&r.id, &r.groupID, &r.pairID, &r.typ, &r.sourceID, &r.targetID, &r.amount, &r.currency, &r.description, &r.date, &r.category, &r.budget, &r.externalID, &r.notes, &r.piggyBankID, &r.cleared, &r.reconciled, &r.recurrenceID, &r.created, &r.updated, &r.deleted); err != nil {
			rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(raw) == 0 {
		return nil, nil
	}

	tags := make(map[string][]string, len(raw))
	for start := 0; start < len(raw); start += 500 {
		end := min(start+500, len(raw))
		placeholders := make([]string, end-start)
		chunkArgs := make([]any, end-start)
		for i := start; i < end; i++ {
			placeholders[i-start] = `?`
			chunkArgs[i-start] = raw[i].id
		}
		tagRows, err := s.query(ctx, `SELECT transaction_id, tag_id FROM transaction_tags WHERE transaction_id IN (`+strings.Join(placeholders, `,`)+`) ORDER BY transaction_id, tag_id`, chunkArgs...)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var txID, tagID string
			if err := tagRows.Scan(&txID, &tagID); err != nil {
				tagRows.Close()
				return nil, err
			}
			tags[txID] = append(tags[txID], tagID)
		}
		if err := tagRows.Err(); err != nil {
			tagRows.Close()
			return nil, err
		}
		tagRows.Close()
	}

	out := make([]domain.Transaction, 0, len(raw))
	for _, r := range raw {
		var tx domain.Transaction
		tx.ID, tx.GroupID, tx.PairID, tx.SourceID, tx.TargetID, tx.Description = r.id, r.groupID, r.pairID, r.sourceID, r.targetID, r.description
		tx.Type = domain.TransactionType(r.typ)
		tx.Amount, err = domain.NewMoney(r.amount, r.currency)
		if err != nil {
			return nil, err
		}
		tx.Date, _ = time.Parse(time.RFC3339, r.date)
		tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, r.created)
		tx.CategoryID = r.category.String
		tx.BudgetID = r.budget.String
		tx.ExternalID = r.externalID.String
		tx.Notes = r.notes
		tx.PiggyBankID = r.piggyBankID.String
		tx.Cleared = r.cleared != 0
		tx.Reconciled = r.reconciled != 0
		tx.RecurrenceID = r.recurrenceID.String
		tx.Deleted = r.deleted.Valid
		if r.updated.Valid {
			tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, r.updated.String)
		}
		tx.TagIDs = tags[tx.ID]
		out = append(out, tx)
	}
	return out, nil
}

// TransactionListOptions describes the server-side filter, sort and page for
// GET /transactions. Pushing these into SQL avoids loading and tagging the
// whole journal for every paginated request.
type TransactionListOptions struct {
	AccountID  string
	Type       string
	CategoryID string
	TagID      string
	BudgetID   string
	DateFrom   string
	DateTo     string
	Search     string
	Sort       string
	Order      string
	Limit      int
	Offset     int
}

// ListTransactionsPage returns one page of active transactions and the total
// number of matching rows. Filtering/sorting/pagination happen in SQL and tags
// are loaded only for the rows on the page.
func (s *Store) ListTransactionsPage(ctx context.Context, opts TransactionListOptions) ([]domain.Transaction, int, error) {
	where := []string{`owner_id=?`, `deleted_at IS NULL`}
	args := []any{s.owner(ctx)}
	if opts.AccountID != "" {
		where = append(where, `(source_id=? OR target_id=?)`)
		args = append(args, opts.AccountID, opts.AccountID)
	}
	if opts.Type != "" {
		where = append(where, `type=?`)
		args = append(args, opts.Type)
	}
	if opts.CategoryID != "" {
		where = append(where, `category_id=?`)
		args = append(args, opts.CategoryID)
	}
	if opts.BudgetID != "" {
		where = append(where, `budget_id=?`)
		args = append(args, opts.BudgetID)
	}
	if opts.TagID != "" {
		where = append(where, `EXISTS (SELECT 1 FROM transaction_tags tt WHERE tt.transaction_id=transactions.id AND tt.tag_id=?)`)
		args = append(args, opts.TagID)
	}
	if opts.DateFrom != "" {
		where = append(where, `substr(tx_date,1,10) >= ?`)
		args = append(args, opts.DateFrom)
	}
	if opts.DateTo != "" {
		where = append(where, `substr(tx_date,1,10) <= ?`)
		args = append(args, opts.DateTo)
	}
	if opts.Search != "" {
		where = append(where, `instr(lower(description || ' ' || notes || ' ' || COALESCE(external_id,'') || ' ' || COALESCE(category_id,'') || ' ' || source_id || ' ' || target_id), ?) > 0`)
		args = append(args, strings.ToLower(opts.Search))
	}
	whereSQL := strings.Join(where, ` AND `)
	var total int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM transactions WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.Transaction{}, 0, nil
	}

	direction := `ASC`
	if strings.EqualFold(opts.Order, "desc") {
		direction = `DESC`
	}
	orderBy := `tx_date DESC, created_at DESC`
	switch opts.Sort {
	case "":
		// preserve the default journal order
	case "amount":
		orderBy = `CAST(amount AS REAL) ` + direction + `, tx_date DESC, created_at DESC`
	case "description":
		orderBy = `lower(description) ` + direction + `, tx_date DESC, created_at DESC`
	case "created_at":
		orderBy = `created_at ` + direction + `, tx_date DESC, created_at DESC`
	case "type":
		orderBy = `type ` + direction + `, tx_date DESC, created_at DESC`
	default:
		orderBy = `tx_date ` + direction + `, created_at DESC`
	}
	page, err := s.queryTransactionsSQL(ctx, whereSQL, args, orderBy, opts.Limit, opts.Offset)
	if err != nil {
		return nil, 0, err
	}
	if page == nil {
		page = []domain.Transaction{}
	}
	return page, total, nil
}

func (s *Store) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.queryTransactions(ctx, `owner_id=? AND deleted_at IS NULL`, s.owner(ctx))
}

// UpdateTransactionMetadata persists rule-mutable fields for one journal line.
func (s *Store) UpdateTransactionMetadata(ctx context.Context, tx domain.Transaction) error {
	return s.exec(ctx, `UPDATE transactions SET description=?,category_id=?,budget_id=?,notes=?,cleared=?,reconciled=?,updated_at=? WHERE id=? AND owner_id=?`,
		tx.Description, nullString(tx.CategoryID), nullString(tx.BudgetID), tx.Notes, tx.Cleared, tx.Reconciled,
		time.Now().UTC().Format(time.RFC3339Nano), tx.ID, s.owner(ctx))
}

// ReplaceTransactionTags replaces the tag list of one journal line.
func (s *Store) ReplaceTransactionTags(ctx context.Context, txID string, tagIDs []string) error {
	if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE transaction_id=?`, txID); err != nil {
		return err
	}
	for _, tagID := range tagIDs {
		if err := s.exec(ctx, `INSERT INTO transaction_tags(transaction_id,tag_id) VALUES (?,?) ON CONFLICT DO NOTHING`, txID, tagID); err != nil {
			return err
		}
	}
	return nil
}

// UpdateTransactionPair updates both mirrored lines of one movement pair
// atomically. oldPairKey is computed from the line before mutation so a pair
// whose metadata changes can still be located. It returns the number of lines
// updated (2 for a normal pair).
func (s *Store) UpdateTransactionPair(ctx context.Context, groupID, oldPairKey string, updated domain.Transaction, replaceTags bool) (int, error) {
	count := 0
	err := s.withTx(ctx, func(tx *Store) error {
		all, err := tx.queryTransactions(ctx, `group_id=? AND owner_id=? AND deleted_at IS NULL`, groupID, s.owner(ctx))
		if err != nil {
			return err
		}
		for _, line := range all {
			if line.PairKey() != oldPairKey {
				continue
			}
			line.Description, line.CategoryID, line.BudgetID = updated.Description, updated.CategoryID, updated.BudgetID
			line.Notes, line.Cleared, line.Reconciled = updated.Notes, updated.Cleared, updated.Reconciled
			if err := tx.UpdateTransactionMetadata(ctx, line); err != nil {
				return err
			}
			if replaceTags {
				if err := tx.ReplaceTransactionTags(ctx, line.ID, updated.TagIDs); err != nil {
					return err
				}
			}
			count++
		}
		return nil
	})
	return count, err
}

// UpdateTransactionLines updates a batch of journal lines atomically.
func (s *Store) UpdateTransactionLines(ctx context.Context, lines []domain.Transaction, replaceTags bool) error {
	return s.withTx(ctx, func(tx *Store) error {
		for _, line := range lines {
			if err := tx.UpdateTransactionMetadata(ctx, line); err != nil {
				return err
			}
			if replaceTags {
				if err := tx.ReplaceTransactionTags(ctx, line.ID, line.TagIDs); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Store) RestoreTransaction(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		row, err := tx.GetTransaction(ctx, id)
		if err != nil {
			return err
		}
		lines, err := tx.queryTransactions(ctx, `group_id=? AND owner_id=? AND deleted_at IS NOT NULL`, row.GroupID, s.owner(ctx))
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return nil
		}
		if err := tx.exec(ctx, `UPDATE transactions SET deleted_at=NULL,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NOT NULL`, time.Now().UTC().Format(time.RFC3339Nano), row.GroupID, s.owner(ctx)); err != nil {
			return err
		}
		// Reapply the same balance deltas as transaction creation, once per pair.
		deltas := make(map[string]decimal.Decimal, len(lines))
		for _, line := range uniquePairLines(lines) {
			if d, ok := pairDeltas(line, 1); ok {
				addDeltas(deltas, d)
			}
		}
		return tx.applyBalanceDeltas(ctx, deltas)
	})
}

func (s *Store) ListDeletedTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.listTransactionsByDeletedState(ctx, true)
}

func (s *Store) listTransactionsByDeletedState(ctx context.Context, deleted bool) ([]domain.Transaction, error) {
	if deleted {
		return s.queryTransactions(ctx, `owner_id=? AND deleted_at IS NOT NULL`, s.owner(ctx))
	}
	return s.queryTransactions(ctx, `owner_id=? AND deleted_at IS NULL`, s.owner(ctx))
}
