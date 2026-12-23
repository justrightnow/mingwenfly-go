package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/justrightnow/mingwenfly-go/internal/api"
	"github.com/justrightnow/mingwenfly-go/internal/config"
	"github.com/justrightnow/mingwenfly-go/internal/docs"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// version is injected at build time via -ldflags "-X main.version=vX.Y.Z".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("mingwenfly-go %s\n", version)
		return
	}

	_ = godotenv.Load()
	cfg := config.Load()
	if cfg.WebhookURL != "" {
		log.Printf("deprecated: WEBHOOK_URL is deprecated and will be removed in v1.0; migrate to database webhooks via /api/v1/webhooks")
	}
	if cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "" {
		log.Printf("deprecated: BOOTSTRAP_EMAIL/BOOTSTRAP_PASSWORD bootstrap bearer tokens are deprecated and will be removed in v1.0; register a user and use /api/v1/auth/login")
	}

	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	mailKey, err := mailbox.LoadOrCreateKey(cfg.MailKey, cfg.MailKeyFile)
	if err != nil {
		log.Printf("mail sync disabled: %v", err)
	}
	apiServer := api.New(st).
		WithVersion(version).
		WithWebhook(&notify.Webhook{URL: cfg.WebhookURL, Secret: cfg.WebhookSecret}).
		WithBootstrapAuth(cfg.BootstrapEmail, cfg.BootstrapPassword).
		WithUploadDir(cfg.UploadDir).
		WithMailKey(mailKey).
		WithMailOAuthConfig(mailoauth.DefaultConfig(
			cfg.GoogleOAuthClientID, cfg.GoogleOAuthClientSecret,
			cfg.MicrosoftOAuthClientID, cfg.MicrosoftOAuthClientSecret,
			cfg.MailOAuthRedirectURL,
		)).
		WithMailOAuthFrontendURL(cfg.MailOAuthFrontendURL)
	st.RequireAuth(cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "")
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()
	if interval, parseErr := time.ParseDuration(cfg.MailSyncInterval); parseErr == nil && interval > 0 && len(mailKey) > 0 {
		apiServer.StartMailSync(appCtx, interval)
	} else if parseErr != nil {
		log.Printf("mail sync disabled: invalid MAIL_SYNC_INTERVAL %q: %v", cfg.MailSyncInterval, parseErr)
	}
	if interval, parseErr := time.ParseDuration(cfg.RecurrenceSyncInterval); parseErr == nil && interval > 0 {
		apiServer.StartRecurrenceRunner(appCtx, interval)
	} else if parseErr != nil {
		log.Printf("recurrence runner disabled: invalid RECURRENCE_SYNC_INTERVAL %q: %v", cfg.RecurrenceSyncInterval, parseErr)
	}

	root := http.NewServeMux()
	root.Handle("/healthz", apiServer.Router())
	root.Handle("/api/", apiServer.Router())
	root.Handle("/openapi.json", docs.Handler())
	staticDir := cfg.StaticDir
	if staticDir == "" {
		built := filepath.Join("web", "dist")
		if info, err := os.Stat(filepath.Join(built, "index.html")); err == nil && !info.IsDir() {
			staticDir = built
		} else {
			staticDir = "web"
		}
	}
	root.Handle("/", spaHandler(staticDir))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("mingwenfly-go %s listening on %s (db=%s)", version, srv.Addr, cfg.DBDriver)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	cancelApp()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

// spaHandler serves built frontend assets and falls back to index.html so
// client-side routes such as /accounts work on a hard refresh.
func spaHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		file := filepath.Join(dir, filepath.FromSlash(clean))
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
