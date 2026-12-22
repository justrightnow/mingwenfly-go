package domain

import "time"

// MailFolderState tracks incremental IMAP sync progress for one folder.
type MailFolderState struct {
	UIDValidity uint32    `json:"uidvalidity"`
	LastUID     uint32    `json:"last_uid"`
	LastSyncAt  time.Time `json:"last_sync_at"`
}

// MailAccount is a configured IMAP mailbox used for bill synchronization.
// PasswordCipher is never serialized in API responses.
type MailAccount struct {
	ID                 string                       `json:"id"`
	OwnerID            string                       `json:"-"`
	Name               string                       `json:"name"`
	Email              string                       `json:"email"`
	IMAPHost           string                       `json:"imap_host"`
	IMAPPort           int                          `json:"imap_port"`
	IMAPTLS            bool                         `json:"imap_tls"`
	Username           string                       `json:"username"`
	Provider           string                       `json:"provider"`
	PasswordCipher     string                       `json:"-"`
	HasPassword        bool                         `json:"has_password"`
	OAuthRefreshCipher string                       `json:"-"`
	OAuthAccessCipher  string                       `json:"-"`
	OAuthExpiresAt     *time.Time                   `json:"oauth_expires_at,omitempty"`
	OAuthScope         string                       `json:"oauth_scope,omitempty"`
	HasOAuth           bool                         `json:"has_oauth"`
	Folders            []string                     `json:"folders"`
	SinceDays          int                          `json:"since_days"`
	Enabled            bool                         `json:"enabled"`
	AutoImport         bool                         `json:"auto_import"`
	Mapping            map[string]string            `json:"mapping,omitempty"`
	Defaults           map[string]string            `json:"defaults,omitempty"`
	TypeDefaults       map[string]map[string]string `json:"type_defaults,omitempty"`
	SyncState          map[string]MailFolderState   `json:"sync_state,omitempty"`
	LastSyncAt         *time.Time                   `json:"last_sync_at,omitempty"`
	LastError          string                       `json:"last_error,omitempty"`
	CreatedAt          time.Time                    `json:"created_at"`
	UpdatedAt          time.Time                    `json:"updated_at"`
}

// MailOAuthState is a one-time CSRF/state record for an OAuth authorization
// flow. It is deleted when consumed or when it expires.
type MailOAuthState struct {
	State              string    `json:"state"`
	OwnerID            string    `json:"owner_id"`
	Provider           string    `json:"provider"`
	RedirectURI        string    `json:"redirect_uri"`
	CodeVerifierCipher string    `json:"-"`
	ExpiresAt          time.Time `json:"expires_at"`
	CreatedAt          time.Time `json:"created_at"`
}

// MailMessage records one synchronized email that contained bill attachments.
type MailMessage struct {
	ID              string           `json:"id"`
	AccountID       string           `json:"account_id"`
	Folder          string           `json:"folder"`
	UID             uint32           `json:"uid"`
	MessageID       string           `json:"message_id,omitempty"`
	Subject         string           `json:"subject"`
	Sender          string           `json:"sender"`
	ReceivedAt      time.Time        `json:"received_at"`
	AttachmentCount int              `json:"attachment_count"`
	CSVCount        int              `json:"csv_count"`
	Status          string           `json:"status"`
	Error           string           `json:"error,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	Attachments     []MailAttachment `json:"attachments,omitempty"`
}

// MailAttachment is a CSV/TSV bill file extracted from a synchronized email.
type MailAttachment struct {
	ID            string    `json:"id"`
	AccountID     string    `json:"account_id"`
	MailMessageID string    `json:"mail_message_id"`
	Filename      string    `json:"filename"`
	ContentType   string    `json:"content_type,omitempty"`
	SizeBytes     int       `json:"size_bytes"`
	SHA256        string    `json:"sha256,omitempty"`
	Content       string    `json:"-"`
	Status        string    `json:"status"`
	ImportBatchID string    `json:"import_batch_id,omitempty"`
	Error         string    `json:"error,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// MailOAuthConfig stores provider OAuth client credentials configured through
// the API. ClientSecretCipher is never serialized.
type MailOAuthConfig struct {
	Provider           string    `json:"provider"`
	ClientID           string    `json:"client_id"`
	ClientSecretCipher string    `json:"-"`
	RedirectURL        string    `json:"redirect_url,omitempty"`
	UpdatedAt          time.Time `json:"updated_at"`
}
