package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cikwom/id-x/backend/internal/adminauth"
	"github.com/cikwom/id-x/backend/internal/adminui"
	"github.com/cikwom/id-x/backend/internal/config"
	"github.com/cikwom/id-x/backend/internal/httpapi"
	"github.com/cikwom/id-x/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "error", err)
		os.Exit(1)
	}

	db, err := store.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connection failed")
		os.Exit(1)
	}
	defer db.Close()

	root := http.NewServeMux()
	root.Handle("/api/v1/admin/", adminauth.NewWithComplaintEncryptionKey(db, logger, cfg.ComplaintEncryptionKey))
	adminUI := adminui.New()
	root.Handle("/admin", adminUI)
	root.Handle("/admin.css", adminUI)
	root.Handle("/admin.js", adminUI)
	root.Handle("/", httpapi.NewWithSecuritySettings(db, logger, cfg.ComplaintEncryptionKey, cfg.RateLimitHMACKey, cfg.ComplaintIntakeEnabled))

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("ID-X API starting", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server stopped", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
