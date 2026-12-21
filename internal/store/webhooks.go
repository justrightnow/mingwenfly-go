package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func encodeStringList(values []string) string {
	if values == nil {
		values = []string{}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func decodeStringList(raw string) []string {
	var out []string
	if raw == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func (s *Store) CreateWebhook(ctx context.Context, w domain.Webhook) (domain.Webhook, error) {
	if w.ID == "" {
		w.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	w.CreatedAt = now
	w.UpdatedAt = now
	if w.Events == nil {
		w.Events = []string{}
	}
	err := s.exec(ctx, `INSERT INTO webhooks(id,owner_id,name,url,secret,events_json,active,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		w.ID, s.owner(ctx), w.Name, w.URL, w.Secret, encodeStringList(w.Events), boolInt(w.Active), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	return w, err
}

func (s *Store) GetWebhook(ctx context.Context, id string) (domain.Webhook, error) {
	var w domain.Webhook
	var events, created, updated sql.NullString
	var active int
	err := s.queryRow(ctx, `SELECT id,name,url,secret,events_json,active,created_at,updated_at FROM webhooks WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&w.ID, &w.Name, &w.URL, &w.Secret, &events, &active, &created, &updated)
	if err != nil {
		return domain.Webhook{}, err
	}
	w.Events = decodeStringList(events.String)
	w.Active = active != 0
	w.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
	if updated.Valid {
		w.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated.String)
	}
	return w, nil
}

func (s *Store) ListWebhooks(ctx context.Context) ([]domain.Webhook, error) {
	rows, err := s.query(ctx, `SELECT id,name,url,secret,events_json,active,created_at,updated_at FROM webhooks WHERE owner_id=? ORDER BY created_at`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Webhook
	for rows.Next() {
		var w domain.Webhook
		var events, created, updated sql.NullString
		var active int
		if err := rows.Scan(&w.ID, &w.Name, &w.URL, &w.Secret, &events, &active, &created, &updated); err != nil {
			return nil, err
		}
		w.Events = decodeStringList(events.String)
		w.Active = active != 0
		w.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
		if updated.Valid {
			w.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated.String)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) UpdateWebhook(ctx context.Context, w domain.Webhook) (domain.Webhook, error) {
	now := time.Now().UTC()
	w.UpdatedAt = now
	if w.Events == nil {
		w.Events = []string{}
	}
	err := s.exec(ctx, `UPDATE webhooks SET name=?,url=?,secret=?,events_json=?,active=?,updated_at=? WHERE id=? AND owner_id=?`,
		w.Name, w.URL, w.Secret, encodeStringList(w.Events), boolInt(w.Active), now.Format(time.RFC3339Nano), w.ID, s.owner(ctx))
	return w, err
}

func (s *Store) DeleteWebhook(ctx context.Context, id string) error {
	if err := s.exec(ctx, `DELETE FROM webhook_deliveries WHERE webhook_id=? AND owner_id=?`, id, s.owner(ctx)); err != nil {
		return err
	}
	return s.exec(ctx, `DELETE FROM webhooks WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) CreateWebhookDelivery(ctx context.Context, d domain.WebhookDelivery) (domain.WebhookDelivery, error) {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	if d.Attempts <= 0 {
		d.Attempts = 1
	}
	err := s.exec(ctx, `INSERT INTO webhook_deliveries(id,owner_id,webhook_id,event,url,payload,status_code,response_body,error,success,attempts,duration_ms,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, s.owner(ctx), d.WebhookID, d.Event, d.URL, d.Payload, d.StatusCode, d.ResponseBody, d.Error, boolInt(d.Success), d.Attempts, d.DurationMS, d.CreatedAt.Format(time.RFC3339Nano))
	return d, err
}

func (s *Store) GetWebhookDelivery(ctx context.Context, id string) (domain.WebhookDelivery, error) {
	var d domain.WebhookDelivery
	var created string
	var success int
	err := s.queryRow(ctx, `SELECT id,webhook_id,event,url,payload,status_code,response_body,error,success,attempts,duration_ms,created_at FROM webhook_deliveries WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&d.ID, &d.WebhookID, &d.Event, &d.URL, &d.Payload, &d.StatusCode, &d.ResponseBody, &d.Error, &success, &d.Attempts, &d.DurationMS, &created)
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	d.Success = success != 0
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return d, nil
}

func (s *Store) ListWebhookDeliveries(ctx context.Context, webhookID string, limit int) ([]domain.WebhookDelivery, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `SELECT id,webhook_id,event,url,payload,status_code,response_body,error,success,attempts,duration_ms,created_at FROM webhook_deliveries WHERE owner_id=?`
	args := []any{s.owner(ctx)}
	if webhookID != "" {
		query += ` AND webhook_id=?`
		args = append(args, webhookID)
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WebhookDelivery
	for rows.Next() {
		var d domain.WebhookDelivery
		var created string
		var success int
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.Event, &d.URL, &d.Payload, &d.StatusCode, &d.ResponseBody, &d.Error, &success, &d.Attempts, &d.DurationMS, &created); err != nil {
			return nil, err
		}
		d.Success = success != 0
		d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) CreateNotification(ctx context.Context, n domain.Notification) (domain.Notification, error) {
	if n.ID == "" {
		n.ID = uuid.NewString()
	}
	if n.Type == "" {
		n.Type = "info"
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	err := s.exec(ctx, `INSERT INTO notifications(id,owner_id,title,message,type,read,created_at) VALUES (?,?,?,?,?,?,?)`,
		n.ID, s.owner(ctx), n.Title, n.Message, n.Type, boolInt(n.Read), n.CreatedAt.Format(time.RFC3339Nano))
	return n, err
}

func (s *Store) ListNotifications(ctx context.Context, unreadOnly bool, limit int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `SELECT id,title,message,type,read,created_at FROM notifications WHERE owner_id=?`
	args := []any{s.owner(ctx)}
	if unreadOnly {
		query += ` AND read=0`
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Notification
	for rows.Next() {
		var n domain.Notification
		var read int
		var created string
		if err := rows.Scan(&n.ID, &n.Title, &n.Message, &n.Type, &read, &created); err != nil {
			return nil, err
		}
		n.Read = read != 0
		n.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) MarkNotificationRead(ctx context.Context, id string, read bool) error {
	return s.exec(ctx, `UPDATE notifications SET read=? WHERE id=? AND owner_id=?`, boolInt(read), id, s.owner(ctx))
}

func (s *Store) MarkAllNotificationsRead(ctx context.Context) error {
	return s.exec(ctx, `UPDATE notifications SET read=1 WHERE read=0 AND owner_id=?`, s.owner(ctx))
}

func (s *Store) DeleteNotification(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM notifications WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}
