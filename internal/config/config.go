package config

import (
	"os"
)

// Config holds runtime configuration for the server.
type Config struct {
	Port      string
	DBDriver  string
	DBDSN     string
	CORS      string
	StaticDir string
}

// Load reads configuration from environment variables with sane defaults.
func Load() Config {
	return Config{
		Port:      get("PORT", "8080"),
		DBDriver:  get("DB_DRIVER", "sqlite"),
		DBDSN:     get("DB_DSN", "data/mingwenfly.db"),
		CORS:      get("CORS_ORIGIN", "*"),
		StaticDir: get("STATIC_DIR", ""),
	}
}

func get(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
