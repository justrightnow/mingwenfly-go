package store

import (
	"context"
	"database/sql"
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
		all, err := tx.ListTransactions(ctx)
		if err != nil {
			return err
		}
		lines := make([]domain.Transaction, 0, 2)
		for _, line := range all {
			if line.GroupID == row.GroupID {
				lines = append(lines, line)
			}
		}
		if len(lines) == 0 {
			return nil
		}
		deletedAt := time.Now().UTC().Format(time.RFC3339Nano)
		// Soft-delete the whole group (including all splits) and reverse each
		// movement pair once in the same transaction.
		if err := tx.exec(ctx, `UPDATE transactions SET deleted_at=?,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NULL`, deletedAt, deletedAt, row.GroupID, s.owner(ctx)); err != nil {
			return err
		}
		deltas := make(map[string]decimal.Decimal, len(lines))
		for _, line := range uniquePairLines(lines) {
			if d, ok := pairDeltas(line, -1); ok {
				addDeltas(deltas, d)
			}
		}
		return tx.applyBalanceDeltas(ctx, deltas)
	})
}

func (s *Store) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := s.query(ctx, `SELECT id,group_id,pair_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE owner_id=? ORDER BY tx_date DESC, created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	// Materialize the outer rows before issuing per-transaction tag queries:
	// :memory: SQLite is configured with a single connection.
	type txRow struct {
		id, groupID, pairID, typ, sourceID, targetID, amount, currency, description, date, created string
		category, budget, externalID, piggyBankID, recurrenceID, updated, deleted          sql.NullString
		notes                                                                              string
		cleared                                                                            int
		reconciled                                                                         int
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
	var out []domain.Transaction
	for _, r := range raw {
		if r.deleted.Valid {
			continue
		}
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
		if r.updated.Valid {
			tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, r.updated.String)
		}
		tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, tx.ID)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var id string
			if err := tagRows.Scan(&id); err != nil {
				tagRows.Close()
				return nil, err
			}
			tx.TagIDs = append(tx.TagIDs, id)
		}
		tagRows.Close()
		out = append(out, tx)
	}
	return out, nil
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
		all, err := tx.ListTransactions(ctx)
		if err != nil {
			return err
		}
		for _, line := range all {
			if line.GroupID != groupID || line.PairKey() != oldPairKey {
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
		deleted, err := tx.ListDeletedTransactions(ctx)
		if err != nil {
			return err
		}
		lines := make([]domain.Transaction, 0, 2)
		for _, line := range deleted {
			if line.GroupID == row.GroupID {
				lines = append(lines, line)
			}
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
	comparison := "IS NULL"
	if deleted {
		comparison = "IS NOT NULL"
	}
	rows, err := s.query(ctx, `SELECT id,group_id,pair_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE deleted_at `+comparison+` AND owner_id=? ORDER BY tx_date DESC, created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	// Materialize rows before per-transaction tag lookups with SQLite's single connection.
	type txRow struct {
		id, groupID, pairID, typ, sourceID, targetID, amount, currency, description, date, created string
		category, budget, externalID, piggyBankID, recurrenceID, updated, deleted          sql.NullString
		notes                                                                              string
		cleared                                                                            int
		reconciled                                                                         int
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
	out := make([]domain.Transaction, 0, len(raw))
	for _, r := range raw {
		tx := domain.Transaction{ID: r.id, GroupID: r.groupID, PairID: r.pairID, SourceID: r.sourceID, TargetID: r.targetID, Description: r.description, Type: domain.TransactionType(r.typ), CategoryID: r.category.String, BudgetID: r.budget.String, ExternalID: r.externalID.String, Notes: r.notes, PiggyBankID: r.piggyBankID.String, Cleared: r.cleared != 0, Reconciled: r.reconciled != 0, RecurrenceID: r.recurrenceID.String, Deleted: deleted}
		tx.Amount, err = domain.NewMoney(r.amount, r.currency)
		if err != nil {
			return nil, err
		}
		tx.Date, _ = time.Parse(time.RFC3339, r.date)
		tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, r.created)
		if r.updated.Valid {
			tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, r.updated.String)
		}
		tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, tx.ID)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var tagID string
			if err := tagRows.Scan(&tagID); err != nil {
				tagRows.Close()
				return nil, err
			}
			tx.TagIDs = append(tx.TagIDs, tagID)
		}
		tagRows.Close()
		out = append(out, tx)
	}
	return out, nil
}
