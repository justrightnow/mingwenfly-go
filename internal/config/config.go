package config

import (
	"os"
)

// Config holds runtime configuration for the server.
type Config struct {
	Port                       string
	DBDriver                   string
	DBDSN                      string
	CORS                       string
	StaticDir                  string
	BootstrapEmail             string
	BootstrapPassword          string
	WebhookURL                 string
	WebhookSecret              string
	UploadDir                  string
	MailKey                    string
	MailKeyFile                string
	MailSyncInterval           string
	RecurrenceSyncInterval     string
	GoogleOAuthClientID        string
	GoogleOAuthClientSecret    string
	MicrosoftOAuthClientID     string
	MicrosoftOAuthClientSecret string
	MailOAuthRedirectURL       string
	MailOAuthFrontendURL       string
}

// Load reads configuration from environment variables with sane defaults.
func Load() Config {
	return Config{
		Port:                       get("PORT", "8080"),
		DBDriver:                   get("DB_DRIVER", "sqlite"),
		DBDSN:                      get("DB_DSN", "data/mingwenfly.db"),
		CORS:                       get("CORS_ORIGIN", "*"),
		StaticDir:                  get("STATIC_DIR", ""),
		BootstrapEmail:             get("BOOTSTRAP_EMAIL", ""),
		BootstrapPassword:          get("BOOTSTRAP_PASSWORD", ""),
		WebhookURL:                 get("WEBHOOK_URL", ""),
		WebhookSecret:              get("WEBHOOK_SECRET", ""),
		UploadDir:                  get("UPLOAD_DIR", "data/uploads"),
		MailKey:                    get("MAIL_SECRET_KEY", ""),
		MailKeyFile:                get("MAIL_KEY_FILE", "data/mail.key"),
		MailSyncInterval:           get("MAIL_SYNC_INTERVAL", "15m"),
		RecurrenceSyncInterval:     get("RECURRENCE_SYNC_INTERVAL", "15m"),
		GoogleOAuthClientID:        get("GOOGLE_OAUTH_CLIENT_ID", ""),
		GoogleOAuthClientSecret:    get("GOOGLE_OAUTH_CLIENT_SECRET", ""),
		MicrosoftOAuthClientID:     get("MICROSOFT_OAUTH_CLIENT_ID", ""),
		MicrosoftOAuthClientSecret: get("MICROSOFT_OAUTH_CLIENT_SECRET", ""),
		MailOAuthRedirectURL:       get("MAIL_OAUTH_REDIRECT_URL", ""),
		MailOAuthFrontendURL:       get("MAIL_OAUTH_FRONTEND_URL", ""),
	}
}

func get(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
