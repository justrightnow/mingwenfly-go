package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/justrightnow/mingwenfly-go/internal/api"
	"github.com/justrightnow/mingwenfly-go/internal/config"
	"github.com/justrightnow/mingwenfly-go/internal/docs"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()

	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	apiServer := api.New(st).
		WithWebhook(&notify.Webhook{URL: cfg.WebhookURL, Secret: cfg.WebhookSecret}).
		WithBootstrapAuth(cfg.BootstrapEmail, cfg.BootstrapPassword).
		WithUploadDir(cfg.UploadDir)
	st.RequireAuth(cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "")

	root := http.NewServeMux()
	root.Handle("/healthz", apiServer.Router())
	root.Handle("/api/", apiServer.Router())
	root.Handle("/openapi.json", docs.Handler())
	if cfg.StaticDir != "" {
		root.Handle("/", http.FileServer(http.Dir(cfg.StaticDir)))
	} else {
		root.Handle("/", http.FileServer(http.Dir(filepath.Join("web"))))
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("mingwenfly-go listening on %s (db=%s)", srv.Addr, cfg.DBDriver)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
