package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Store) CreateAttachment(ctx context.Context, a domain.Attachment, storagePath string) (domain.Attachment, error) {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.ObjectType == "" || a.ObjectID == "" || a.Filename == "" {
		return domain.Attachment{}, errors.New("object_type, object_id and filename are required")
	}
	a.CreatedAt = time.Now().UTC()
	err := s.exec(ctx, `INSERT INTO attachments(id,owner_id,object_type,object_id,filename,content_type,size,storage_path,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		a.ID, s.owner(ctx), a.ObjectType, a.ObjectID, a.Filename, a.ContentType, a.Size, storagePath, a.CreatedAt.Format(time.RFC3339Nano))
	return a, err
}

func (s *Store) ListAttachments(ctx context.Context, objectType, objectID string) ([]domain.Attachment, error) {
	rows, err := s.query(ctx, `SELECT id,object_type,object_id,filename,content_type,size,created_at FROM attachments WHERE object_type=? AND object_id=? AND owner_id=? ORDER BY created_at DESC`, objectType, objectID, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Attachment
	for rows.Next() {
		var a domain.Attachment
		var created string
		if err := rows.Scan(&a.ID, &a.ObjectType, &a.ObjectID, &a.Filename, &a.ContentType, &a.Size, &created); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetAttachment(ctx context.Context, id string) (domain.Attachment, string, error) {
	var a domain.Attachment
	var storagePath, created string
	err := s.queryRow(ctx, `SELECT id,object_type,object_id,filename,content_type,size,storage_path,created_at FROM attachments WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&a.ID, &a.ObjectType, &a.ObjectID, &a.Filename, &a.ContentType, &a.Size, &storagePath, &created)
	if err != nil {
		return domain.Attachment{}, "", err
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, storagePath, nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id string) (string, error) {
	_, path, err := s.GetAttachment(ctx, id)
	if err != nil {
		return "", err
	}
	return path, s.exec(ctx, `DELETE FROM attachments WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}
