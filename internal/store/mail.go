package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

const mailAccountColumns = `id,owner_id,name,email,imap_host,imap_port,imap_tls,username,provider,password_cipher,oauth_refresh_cipher,oauth_access_cipher,oauth_expires_at,oauth_scope,folders_json,since_days,enabled,auto_import,mapping_json,defaults_json,type_defaults_json,sync_state_json,last_sync_at,last_error,created_at,updated_at`

func scanMailAccount(row rowScanner) (domain.MailAccount, error) {
	var a domain.MailAccount
	var tls, enabled, autoImport int
	var folders, mapping, defaults, typeDefaults, syncState, lastError, created, updated string
	var lastSyncNull, oauthExpiresNull sql.NullString
	if err := row.Scan(&a.ID, &a.OwnerID, &a.Name, &a.Email, &a.IMAPHost, &a.IMAPPort, &tls, &a.Username,
		&a.Provider, &a.PasswordCipher, &a.OAuthRefreshCipher, &a.OAuthAccessCipher, &oauthExpiresNull, &a.OAuthScope,
		&folders, &a.SinceDays, &enabled, &autoImport, &mapping, &defaults, &typeDefaults,
		&syncState, &lastSyncNull, &lastError, &created, &updated); err != nil {
		return domain.MailAccount{}, err
	}
	if a.Provider == "" {
		a.Provider = "password"
	}
	a.IMAPTLS = tls != 0
	a.Enabled = enabled != 0
	a.AutoImport = autoImport != 0
	a.HasPassword = a.PasswordCipher != ""
	a.HasOAuth = a.OAuthRefreshCipher != "" || a.OAuthAccessCipher != ""
	_ = json.Unmarshal([]byte(folders), &a.Folders)
	if len(a.Folders) == 0 {
		a.Folders = []string{"INBOX"}
	}
	_ = json.Unmarshal([]byte(mapping), &a.Mapping)
	_ = json.Unmarshal([]byte(defaults), &a.Defaults)
	_ = json.Unmarshal([]byte(typeDefaults), &a.TypeDefaults)
	_ = json.Unmarshal([]byte(syncState), &a.SyncState)
	if a.SyncState == nil {
		a.SyncState = map[string]domain.MailFolderState{}
	}
	if lastSyncNull.Valid && lastSyncNull.String != "" {
		if t, err := time.Parse(time.RFC3339Nano, lastSyncNull.String); err == nil {
			a.LastSyncAt = &t
		}
	}
	if oauthExpiresNull.Valid && oauthExpiresNull.String != "" {
		if t, err := time.Parse(time.RFC3339Nano, oauthExpiresNull.String); err == nil {
			a.OAuthExpiresAt = &t
		}
	}
	a.LastError = lastError
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	a.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return a, nil
}

func (s *Store) CreateMailAccount(ctx context.Context, a domain.MailAccount) (domain.MailAccount, error) {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.Name == "" {
		a.Name = a.Email
	}
	if a.IMAPPort <= 0 {
		a.IMAPPort = 993
	}
	if a.Username == "" {
		a.Username = a.Email
	}
	if a.Provider == "" {
		a.Provider = "password"
	}
	if len(a.Folders) == 0 {
		a.Folders = []string{"INBOX"}
	}
	if a.SinceDays <= 0 {
		a.SinceDays = 30
	}
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	if a.SyncState == nil {
		a.SyncState = map[string]domain.MailFolderState{}
	}
	a.HasPassword = a.PasswordCipher != ""
	a.HasOAuth = a.OAuthRefreshCipher != "" || a.OAuthAccessCipher != ""
	err := s.exec(ctx, `INSERT INTO mail_accounts
        (id,owner_id,name,email,imap_host,imap_port,imap_tls,username,provider,password_cipher,oauth_refresh_cipher,oauth_access_cipher,oauth_expires_at,oauth_scope,folders_json,since_days,enabled,auto_import,mapping_json,defaults_json,type_defaults_json,sync_state_json,last_sync_at,last_error,created_at,updated_at)
        VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, s.owner(ctx), a.Name, a.Email, a.IMAPHost, a.IMAPPort, boolInt(a.IMAPTLS), a.Username,
		a.Provider, a.PasswordCipher, a.OAuthRefreshCipher, a.OAuthAccessCipher, nullTimePtr(a.OAuthExpiresAt), a.OAuthScope,
		marshalImportJSON(a.Folders), a.SinceDays, boolInt(a.Enabled), boolInt(a.AutoImport),
		marshalImportJSON(a.Mapping), marshalImportJSON(a.Defaults), marshalImportJSON(a.TypeDefaults),
		marshalImportJSON(a.SyncState), nullTimePtr(a.LastSyncAt), a.LastError,
		a.CreatedAt.Format(time.RFC3339Nano), a.UpdatedAt.Format(time.RFC3339Nano))
	return a, err
}

func (s *Store) UpdateMailAccount(ctx context.Context, a domain.MailAccount) error {
	if len(a.Folders) == 0 {
		a.Folders = []string{"INBOX"}
	}
	if a.SyncState == nil {
		a.SyncState = map[string]domain.MailFolderState{}
	}
	if a.Provider == "" {
		a.Provider = "password"
	}
	a.HasPassword = a.PasswordCipher != ""
	a.HasOAuth = a.OAuthRefreshCipher != "" || a.OAuthAccessCipher != ""
	a.UpdatedAt = time.Now().UTC()
	return s.exec(ctx, `UPDATE mail_accounts SET
        name=?,email=?,imap_host=?,imap_port=?,imap_tls=?,username=?,provider=?,password_cipher=?,
        oauth_refresh_cipher=?,oauth_access_cipher=?,oauth_expires_at=?,oauth_scope=?,folders_json=?,since_days=?,
        enabled=?,auto_import=?,mapping_json=?,defaults_json=?,type_defaults_json=?,sync_state_json=?,last_sync_at=?,last_error=?,updated_at=?
        WHERE id=? AND owner_id=?`,
		a.Name, a.Email, a.IMAPHost, a.IMAPPort, boolInt(a.IMAPTLS), a.Username, a.Provider, a.PasswordCipher,
		a.OAuthRefreshCipher, a.OAuthAccessCipher, nullTimePtr(a.OAuthExpiresAt), a.OAuthScope,
		marshalImportJSON(a.Folders), a.SinceDays, boolInt(a.Enabled), boolInt(a.AutoImport),
		marshalImportJSON(a.Mapping), marshalImportJSON(a.Defaults), marshalImportJSON(a.TypeDefaults),
		marshalImportJSON(a.SyncState), nullTimePtr(a.LastSyncAt), a.LastError,
		a.UpdatedAt.Format(time.RFC3339Nano), a.ID, s.owner(ctx))
}

// UpdateMailAccountOAuth persists refreshed OAuth tokens for an account.
func (s *Store) UpdateMailAccountOAuth(ctx context.Context, id, accessCipher, refreshCipher string, expiresAt *time.Time, scope string) error {
	return s.exec(ctx, `UPDATE mail_accounts SET oauth_access_cipher=?,oauth_refresh_cipher=?,oauth_expires_at=?,oauth_scope=?,updated_at=? WHERE id=? AND owner_id=?`,
		accessCipher, refreshCipher, nullTimePtr(expiresAt), scope, time.Now().UTC().Format(time.RFC3339Nano), id, s.owner(ctx))
}

// GetMailAccountByProviderEmail finds an account for the current owner by
// provider and email (case-insensitive).
func (s *Store) GetMailAccountByProviderEmail(ctx context.Context, provider, email string) (domain.MailAccount, error) {
	row := s.queryRow(ctx, `SELECT `+mailAccountColumns+` FROM mail_accounts WHERE owner_id=? AND provider=? AND lower(email)=lower(?) ORDER BY created_at LIMIT 1`,
		s.owner(ctx), provider, email)
	return scanMailAccount(row)
}

// CreateMailOAuthState stores a one-time OAuth state value scoped to the
// current owner. Expired states are pruned opportunistically.
func (s *Store) CreateMailOAuthState(ctx context.Context, state, provider, redirectURI, codeVerifierCipher string, expiresAt time.Time) error {
	now := time.Now().UTC()
	_ = s.exec(ctx, `DELETE FROM mail_oauth_states WHERE expires_at <= ?`, now.Format(time.RFC3339Nano))
	return s.exec(ctx, `INSERT INTO mail_oauth_states(state,owner_id,provider,redirect_uri,code_verifier_cipher,expires_at,created_at) VALUES (?,?,?,?,?,?,?)`,
		state, s.owner(ctx), provider, redirectURI, codeVerifierCipher, expiresAt.UTC().Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
}

// ConsumeMailOAuthState atomically reads and deletes a non-expired state.
func (s *Store) ConsumeMailOAuthState(ctx context.Context, state string) (domain.MailOAuthState, error) {
	var out domain.MailOAuthState
	var expires, created string
	expired := false
	err := s.withTx(ctx, func(tx *Store) error {
		if err := tx.queryRow(ctx, `SELECT state,owner_id,provider,redirect_uri,code_verifier_cipher,expires_at,created_at FROM mail_oauth_states WHERE state=?`, state).
			Scan(&out.State, &out.OwnerID, &out.Provider, &out.RedirectURI, &out.CodeVerifierCipher, &expires, &created); err != nil {
			return err
		}
		out.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
		out.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if !out.ExpiresAt.After(time.Now().UTC()) {
			expired = true
		}
		return tx.exec(ctx, `DELETE FROM mail_oauth_states WHERE state=?`, state)
	})
	if err != nil {
		return domain.MailOAuthState{}, err
	}
	if expired {
		return domain.MailOAuthState{}, sql.ErrNoRows
	}
	return out, nil
}

func (s *Store) UpdateMailAccountSync(ctx context.Context, id string, state map[string]domain.MailFolderState, lastSync time.Time, lastError string) error {
	if state == nil {
		state = map[string]domain.MailFolderState{}
	}
	return s.exec(ctx, `UPDATE mail_accounts SET sync_state_json=?,last_sync_at=?,last_error=?,updated_at=? WHERE id=? AND owner_id=?`,
		marshalImportJSON(state), lastSync.Format(time.RFC3339Nano), lastError, time.Now().UTC().Format(time.RFC3339Nano), id, s.owner(ctx))
}

func (s *Store) GetMailAccount(ctx context.Context, id string) (domain.MailAccount, error) {
	row := s.queryRow(ctx, `SELECT `+mailAccountColumns+` FROM mail_accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	return scanMailAccount(row)
}

func (s *Store) ListMailAccounts(ctx context.Context) ([]domain.MailAccount, error) {
	rows, err := s.query(ctx, `SELECT `+mailAccountColumns+` FROM mail_accounts WHERE owner_id=? ORDER BY created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MailAccount, 0)
	for rows.Next() {
		a, err := scanMailAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAllMailAccounts returns accounts across all owners for background sync.
func (s *Store) ListAllMailAccounts(ctx context.Context) ([]domain.MailAccount, error) {
	rows, err := s.query(ctx, `SELECT `+mailAccountColumns+` FROM mail_accounts ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MailAccount, 0)
	for rows.Next() {
		a, err := scanMailAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMailAccount(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		var one int
		if err := tx.queryRow(ctx, `SELECT 1 FROM mail_accounts WHERE id=? AND owner_id=?`, id, tx.owner(ctx)).Scan(&one); err != nil {
			return err
		}
		if err := tx.exec(ctx, `DELETE FROM mail_attachments WHERE account_id=? AND owner_id=?`, id, tx.owner(ctx)); err != nil {
			return err
		}
		if err := tx.exec(ctx, `DELETE FROM mail_messages WHERE account_id=? AND owner_id=?`, id, tx.owner(ctx)); err != nil {
			return err
		}
		return tx.exec(ctx, `DELETE FROM mail_accounts WHERE id=? AND owner_id=?`, id, tx.owner(ctx))
	})
}

func (s *Store) MailMessageExists(ctx context.Context, accountID, folder string, uid uint32, messageID string) (bool, error) {
	var count int
	if messageID != "" {
		if err := s.queryRow(ctx, `SELECT COUNT(*) FROM mail_messages WHERE account_id=? AND owner_id=? AND ((folder=? AND uid=?) OR message_id=?)`,
			accountID, s.owner(ctx), folder, uid, messageID).Scan(&count); err != nil {
			return false, err
		}
	} else {
		if err := s.queryRow(ctx, `SELECT COUNT(*) FROM mail_messages WHERE account_id=? AND owner_id=? AND folder=? AND uid=?`,
			accountID, s.owner(ctx), folder, uid).Scan(&count); err != nil {
			return false, err
		}
	}
	return count > 0, nil
}

// SaveMailMessage persists an email and its extracted CSV attachments atomically.
func (s *Store) SaveMailMessage(ctx context.Context, m domain.MailMessage) (domain.MailMessage, error) {
	now := time.Now().UTC()
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	if m.Status == "" {
		m.Status = "synced"
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.AttachmentCount = len(m.Attachments)
	if m.CSVCount == 0 {
		m.CSVCount = len(m.Attachments)
	}
	err := s.withTx(ctx, func(tx *Store) error {
		if err := tx.exec(ctx, `INSERT INTO mail_messages
            (id,owner_id,account_id,folder,uid,message_id,subject,sender,received_at,attachment_count,csv_count,status,error,created_at)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			m.ID, tx.owner(ctx), m.AccountID, m.Folder, m.UID, m.MessageID, m.Subject, m.Sender,
			m.ReceivedAt.UTC().Format(time.RFC3339Nano), m.AttachmentCount, m.CSVCount, m.Status, m.Error,
			m.CreatedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
		for i := range m.Attachments {
			a := &m.Attachments[i]
			if a.ID == "" {
				a.ID = uuid.NewString()
			}
			a.AccountID = m.AccountID
			a.MailMessageID = m.ID
			if a.Status == "" {
				a.Status = "staged"
			}
			if a.CreatedAt.IsZero() {
				a.CreatedAt = now
			}
			if err := tx.exec(ctx, `INSERT INTO mail_attachments
                (id,owner_id,account_id,mail_message_id,filename,content_type,size_bytes,sha256,content,status,import_batch_id,error,created_at)
                VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				a.ID, tx.owner(ctx), a.AccountID, a.MailMessageID, a.Filename, a.ContentType, a.SizeBytes, a.SHA256,
				a.Content, a.Status, a.ImportBatchID, a.Error, a.CreatedAt.Format(time.RFC3339Nano)); err != nil {
				return err
			}
		}
		return nil
	})
	return m, err
}

func (s *Store) ListMailMessages(ctx context.Context, accountID string, limit int) ([]domain.MailMessage, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	query := `SELECT id,account_id,folder,uid,message_id,subject,sender,received_at,attachment_count,csv_count,status,error,created_at FROM mail_messages WHERE owner_id=?`
	args := []any{s.owner(ctx)}
	if accountID != "" {
		query += ` AND account_id=?`
		args = append(args, accountID)
	}
	query += ` ORDER BY received_at DESC, created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]domain.MailMessage, 0)
	for rows.Next() {
		var m domain.MailMessage
		var received, created string
		if err := rows.Scan(&m.ID, &m.AccountID, &m.Folder, &m.UID, &m.MessageID, &m.Subject, &m.Sender,
			&received, &m.AttachmentCount, &m.CSVCount, &m.Status, &m.Error, &created); err != nil {
			rows.Close()
			return nil, err
		}
		m.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received)
		m.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range out {
		atts, err := s.listMailAttachments(ctx, out[i].ID, false)
		if err != nil {
			return nil, err
		}
		out[i].Attachments = atts
	}
	return out, nil
}

func (s *Store) listMailAttachments(ctx context.Context, messageID string, includeContent bool) ([]domain.MailAttachment, error) {
	cols := `id,account_id,mail_message_id,filename,content_type,size_bytes,sha256,status,import_batch_id,error,created_at`
	if includeContent {
		cols += `,content`
	}
	rows, err := s.query(ctx, `SELECT `+cols+` FROM mail_attachments WHERE mail_message_id=? AND owner_id=? ORDER BY created_at`, messageID, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MailAttachment, 0)
	for rows.Next() {
		var a domain.MailAttachment
		var created string
		dest := []any{&a.ID, &a.AccountID, &a.MailMessageID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.SHA256,
			&a.Status, &a.ImportBatchID, &a.Error, &created}
		if includeContent {
			dest = append(dest, &a.Content)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetMailAttachment(ctx context.Context, id string) (domain.MailAttachment, error) {
	var a domain.MailAttachment
	var created string
	err := s.queryRow(ctx, `SELECT id,account_id,mail_message_id,filename,content_type,size_bytes,sha256,status,import_batch_id,error,created_at,content
        FROM mail_attachments WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(
		&a.ID, &a.AccountID, &a.MailMessageID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.SHA256,
		&a.Status, &a.ImportBatchID, &a.Error, &created, &a.Content)
	if err != nil {
		return domain.MailAttachment{}, err
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, nil
}

func (s *Store) UpdateMailAttachment(ctx context.Context, a domain.MailAttachment) error {
	return s.exec(ctx, `UPDATE mail_attachments SET status=?,import_batch_id=?,error=? WHERE id=? AND owner_id=?`,
		a.Status, a.ImportBatchID, a.Error, a.ID, s.owner(ctx))
}

func (s *Store) GetMailMessage(ctx context.Context, id string) (domain.MailMessage, error) {
	var m domain.MailMessage
	var received, created string
	err := s.queryRow(ctx, `SELECT id,account_id,folder,uid,message_id,subject,sender,received_at,attachment_count,csv_count,status,error,created_at
        FROM mail_messages WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(
		&m.ID, &m.AccountID, &m.Folder, &m.UID, &m.MessageID, &m.Subject, &m.Sender, &received,
		&m.AttachmentCount, &m.CSVCount, &m.Status, &m.Error, &created)
	if err != nil {
		return domain.MailMessage{}, err
	}
	m.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received)
	m.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	atts, err := s.listMailAttachments(ctx, m.ID, false)
	if err != nil {
		return domain.MailMessage{}, err
	}
	m.Attachments = atts
	return m, nil
}

var errMailNotFound = errors.New("mail account not found")

func normalizeMailFolders(folders []string) []string {
	out := make([]string, 0, len(folders))
	seen := map[string]bool{}
	for _, f := range folders {
		f = strings.TrimSpace(f)
		if f == "" || seen[strings.ToLower(f)] {
			continue
		}
		seen[strings.ToLower(f)] = true
		out = append(out, f)
	}
	if len(out) == 0 {
		out = append(out, "INBOX")
	}
	return out
}
