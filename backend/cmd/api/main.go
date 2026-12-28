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
	"github.com/cikwom/id-x/backend/internal/evidence"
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

	var evidenceProcessor *evidence.Processor
	if cfg.EvidenceStorageEnabled {
		var quarantineRaw, cleanRaw evidence.RawObjectStore
		switch cfg.EvidenceStorageBackend {
		case "s3":
			storageContext, cancelStorageContext := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancelStorageContext()
			var storageErr error
			quarantineRaw, storageErr = evidence.NewS3RawStore(storageContext, cfg.EvidenceS3Endpoint, cfg.EvidenceS3Region, cfg.EvidenceS3QuarantineBucket, "quarantine", cfg.EvidenceS3AccessKey, cfg.EvidenceS3SecretKey)
			if storageErr != nil {
				logger.Error("evidence quarantine S3 configuration failed", "error", storageErr)
				os.Exit(1)
			}
			cleanRaw, storageErr = evidence.NewS3RawStore(storageContext, cfg.EvidenceS3Endpoint, cfg.EvidenceS3Region, cfg.EvidenceS3CleanBucket, "clean", cfg.EvidenceS3AccessKey, cfg.EvidenceS3SecretKey)
			if storageErr != nil {
				logger.Error("evidence clean S3 configuration failed", "error", storageErr)
				os.Exit(1)
			}
		default:
			quarantineStore, storageErr := evidence.NewFileStore(cfg.EvidenceQuarantineRoot)
			if storageErr != nil {
				logger.Error("evidence quarantine storage configuration failed", "error", storageErr)
				os.Exit(1)
			}
			cleanStore, storageErr := evidence.NewFileStore(cfg.EvidenceCleanRoot)
			if storageErr != nil {
				logger.Error("evidence clean storage configuration failed", "error", storageErr)
				os.Exit(1)
			}
			quarantineRaw = quarantineStore
			cleanRaw = cleanStore
		}
		quarantine, storageErr := evidence.NewEncryptedStoreWithKeyring(quarantineRaw, cfg.EvidenceEncryptionKeys, cfg.EvidenceEncryptionKeyVersion)
		if storageErr != nil {
			logger.Error("evidence quarantine encryption configuration failed", "error", storageErr)
			os.Exit(1)
		}
		cleanStore, storageErr := evidence.NewEncryptedStoreWithKeyring(cleanRaw, cfg.EvidenceEncryptionKeys, cfg.EvidenceEncryptionKeyVersion)
		if storageErr != nil {
			logger.Error("evidence clean encryption configuration failed", "error", storageErr)
			os.Exit(1)
		}
		evidenceProcessor = &evidence.Processor{
			Quarantine: quarantine,
			Clean: cleanStore,
			Scanner: evidence.ClamAVScanner{Address: cfg.EvidenceClamAVAddress, Timeout: cfg.EvidenceScannerTimeout, MaxSignatureAge: cfg.EvidenceClamAVMaxSignatureAge},
		}
	}

	if evidenceProcessor != nil {
		keyringContext, cancelKeyringContext := context.WithTimeout(context.Background(), 10*time.Second)
		if err := evidence.ValidateManifestKeyVersions(keyringContext, db, evidenceProcessor); err != nil {
			cancelKeyringContext()
			logger.Error("evidence keyring does not cover all stored manifest versions", "error", err)
			os.Exit(1)
		}
		cancelKeyringContext()
	}
	root := http.NewServeMux()
	root.Handle("/api/v1/admin/", adminauth.NewWithEvidenceProcessor(db, logger, cfg.ComplaintEncryptionKey, evidenceProcessor))
	adminUI := adminui.New()
	root.Handle("/admin", adminUI)
	root.Handle("/admin.css", adminUI)
	root.Handle("/admin.js", adminUI)
	root.Handle("/", httpapi.NewWithEvidenceSettings(db, logger, cfg.ComplaintEncryptionKey, cfg.RateLimitHMACKey, cfg.ComplaintIntakeEnabled, evidenceProcessor))

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       3 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if evidenceProcessor != nil {
		go evidence.RunPendingScanRetries(ctx, db, evidenceProcessor, logger, time.Minute)
	}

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
