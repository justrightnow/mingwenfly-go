package store

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// CreateTransactionLink stores a link between two transactions.
func (s *Store) CreateTransactionLink(ctx context.Context, link domain.TransactionLink) (domain.TransactionLink, error) {
	if link.ID == "" {
		link.ID = uuid.NewString()
	}
	if link.LinkType == "" {
		link.LinkType = "related"
	}
	if link.CreatedAt.IsZero() {
		link.CreatedAt = time.Now().UTC()
	}
	err := s.exec(ctx, `INSERT INTO transaction_links(id,owner_id,from_transaction_id,to_transaction_id,link_type,notes,created_at) VALUES (?,?,?,?,?,?,?)`,
		link.ID, s.owner(ctx), link.FromID, link.ToID, link.LinkType, link.Notes, link.CreatedAt.Format(time.RFC3339Nano))
	return link, err
}

func (s *Store) scanTransactionLink(scan func(dest ...any) error) (domain.TransactionLink, error) {
	var link domain.TransactionLink
	var created string
	if err := scan(&link.ID, &link.FromID, &link.ToID, &link.LinkType, &link.Notes, &created); err != nil {
		return domain.TransactionLink{}, err
	}
	link.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return link, nil
}

// activeLinkClause restricts links to pairs whose two transactions are both
// active (not soft-deleted). Links are retained so restoring a transaction
// makes its links visible again.
const activeLinkClause = ` EXISTS (SELECT 1 FROM transactions f WHERE f.id=l.from_transaction_id AND f.owner_id=? AND f.deleted_at IS NULL)
 AND EXISTS (SELECT 1 FROM transactions t WHERE t.id=l.to_transaction_id AND t.owner_id=? AND t.deleted_at IS NULL)`

// GetTransactionLink returns one visible link owned by the current scope.
func (s *Store) GetTransactionLink(ctx context.Context, id string) (domain.TransactionLink, error) {
	row := s.queryRow(ctx, `SELECT l.id,l.from_transaction_id,l.to_transaction_id,l.link_type,l.notes,l.created_at FROM transaction_links l WHERE l.id=? AND l.owner_id=? AND`+activeLinkClause, id, s.owner(ctx), s.owner(ctx), s.owner(ctx))
	return s.scanTransactionLink(row.Scan)
}

// ListTransactionLinks lists visible links, optionally filtered by transaction
// ID or type.
func (s *Store) ListTransactionLinks(ctx context.Context, transactionID, linkType string) ([]domain.TransactionLink, error) {
	query := `SELECT l.id,l.from_transaction_id,l.to_transaction_id,l.link_type,l.notes,l.created_at FROM transaction_links l WHERE l.owner_id=? AND` + activeLinkClause
	args := []any{s.owner(ctx), s.owner(ctx), s.owner(ctx)}
	if transactionID != "" {
		query += ` AND (l.from_transaction_id=? OR l.to_transaction_id=?)`
		args = append(args, transactionID, transactionID)
	}
	if linkType != "" {
		query += ` AND l.link_type=?`
		args = append(args, linkType)
	}
	query += ` ORDER BY l.created_at DESC`
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.TransactionLink
	for rows.Next() {
		link, err := s.scanTransactionLink(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, rows.Err()
}

// DeleteTransactionLink removes a link owned by the current scope.
func (s *Store) DeleteTransactionLink(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM transaction_links WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

// SetTransactionReconciled updates the reconciled and cleared state for a whole
// transaction group.
func (s *Store) SetTransactionReconciled(ctx context.Context, txID string, reconciled, cleared bool) error {
	tx, err := s.GetTransaction(ctx, txID)
	if err != nil {
		return err
	}
	return s.exec(ctx, `UPDATE transactions SET reconciled=?,cleared=?,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NULL`,
		boolInt(reconciled), boolInt(cleared), time.Now().UTC().Format(time.RFC3339Nano), tx.GroupID, s.owner(ctx))
}
