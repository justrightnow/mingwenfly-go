package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/justrightnow/mingwenfly-go/internal/api"
	"github.com/justrightnow/mingwenfly-go/internal/config"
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
		WithBootstrapAuth(cfg.BootstrapEmail, cfg.BootstrapPassword)
	st.RequireAuth(cfg.BootstrapEmail != "" && cfg.BootstrapPassword != "")

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer.Router(),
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
