package store

import (
	"context"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// SaveMailOAuthConfig upserts provider OAuth client credentials. The secret
// must already be encrypted by the caller.
func (s *Store) SaveMailOAuthConfig(ctx context.Context, provider, clientID, clientSecretCipher, redirectURL string) error {
	return s.exec(ctx, `INSERT INTO mail_oauth_configs(provider, client_id, client_secret_cipher, redirect_url, updated_at)
		VALUES (?,?,?,?,?)
		ON CONFLICT(provider) DO UPDATE SET
			client_id=excluded.client_id,
			client_secret_cipher=excluded.client_secret_cipher,
			redirect_url=excluded.redirect_url,
			updated_at=excluded.updated_at`,
		provider, clientID, clientSecretCipher, redirectURL, time.Now().UTC().Format(time.RFC3339))
}

// ListMailOAuthConfigs returns stored OAuth client configurations.
func (s *Store) ListMailOAuthConfigs(ctx context.Context) ([]domain.MailOAuthConfig, error) {
	rows, err := s.query(ctx, `SELECT provider, client_id, client_secret_cipher, redirect_url, updated_at FROM mail_oauth_configs ORDER BY provider`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MailOAuthConfig
	for rows.Next() {
		var cfg domain.MailOAuthConfig
		var updated string
		if err := rows.Scan(&cfg.Provider, &cfg.ClientID, &cfg.ClientSecretCipher, &cfg.RedirectURL, &updated); err != nil {
			return nil, err
		}
		cfg.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		out = append(out, cfg)
	}
	return out, rows.Err()
}
