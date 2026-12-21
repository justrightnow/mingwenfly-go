package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Store) CreateAuditEntry(ctx context.Context, actor, action, objectType, objectID, metadata string) error {
	return s.exec(ctx, `INSERT INTO audit_log(id,owner_id,action,object_type,object_id,actor,metadata,created_at) VALUES (?,?,?,?,?,?,?,?)`,
		uuid.NewString(), s.owner(ctx), action, objectType, objectID, nullString(actor), nullString(metadata), time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	rows, err := s.query(ctx, `SELECT id,action,object_type,object_id,actor,metadata,created_at FROM audit_log WHERE owner_id=? ORDER BY created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var actor, metadata sql.NullString
		var created string
		if err := rows.Scan(&e.ID, &e.Action, &e.ObjectType, &e.ObjectID, &actor, &metadata, &created); err != nil {
			return nil, err
		}
		e.Actor, e.Metadata = actor.String, metadata.String
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, e)
	}
	return out, rows.Err()
}
