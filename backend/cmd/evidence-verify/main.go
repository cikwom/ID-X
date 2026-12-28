package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/cikwom/id-x/backend/internal/config"
	"github.com/cikwom/id-x/backend/internal/evidence"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "evidence restore verification configuration failed:", err)
		return 1
	}
	if !cfg.EvidenceStorageEnabled {
		fmt.Fprintln(os.Stderr, "evidence storage must be enabled to verify restored manifests and objects")
		return 1
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open verification database failed:", err)
		return 1
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	pingContext, cancelPing := context.WithTimeout(context.Background(), 10*time.Second)
	if err := db.PingContext(pingContext); err != nil {
		cancelPing()
		fmt.Fprintln(os.Stderr, "verification database is unavailable:", err)
		return 1
	}
	cancelPing()

	storageContext, cancelStorage := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelStorage()
	var quarantineRaw, cleanRaw evidence.RawObjectStore
	if cfg.EvidenceStorageBackend == "s3" {
		quarantineRaw, err = evidence.NewS3RawStore(storageContext, cfg.EvidenceS3Endpoint, cfg.EvidenceS3Region, cfg.EvidenceS3QuarantineBucket, "quarantine", cfg.EvidenceS3AccessKey, cfg.EvidenceS3SecretKey)
		if err == nil {
			cleanRaw, err = evidence.NewS3RawStore(storageContext, cfg.EvidenceS3Endpoint, cfg.EvidenceS3Region, cfg.EvidenceS3CleanBucket, "clean", cfg.EvidenceS3AccessKey, cfg.EvidenceS3SecretKey)
		}
	} else {
		quarantineRaw, err = evidence.NewFileStore(cfg.EvidenceQuarantineRoot)
		if err == nil {
			cleanRaw, err = evidence.NewFileStore(cfg.EvidenceCleanRoot)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "open private evidence stores failed:", err)
		return 1
	}

	quarantine, err := evidence.NewEncryptedStoreWithKeyring(quarantineRaw, cfg.EvidenceEncryptionKeys, cfg.EvidenceEncryptionKeyVersion)
	if err != nil {
		fmt.Fprintln(os.Stderr, "configure quarantine encryption keyring failed:", err)
		return 1
	}
	clean, err := evidence.NewEncryptedStoreWithKeyring(cleanRaw, cfg.EvidenceEncryptionKeys, cfg.EvidenceEncryptionKeyVersion)
	if err != nil {
		fmt.Fprintln(os.Stderr, "configure clean encryption keyring failed:", err)
		return 1
	}
	processor := &evidence.Processor{Quarantine:quarantine, Clean:clean}
	ctx := context.Background()
	if err := evidence.ValidateManifestKeyVersions(ctx, db, processor); err != nil {
		fmt.Fprintln(os.Stderr, "restored evidence keyring validation failed:", err)
		return 2
	}
	summary, err := evidence.VerifyManifestObjects(ctx, db, quarantine, clean)
	if err != nil {
		fmt.Fprintln(os.Stderr, "evidence restore verification failed:", err)
		return 2
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(summary); err != nil {
		fmt.Fprintln(os.Stderr, "write verification summary failed:", err)
		return 1
	}
	if summary.Missing > 0 || summary.Corrupt > 0 || summary.MissingKey > 0 || summary.Unavailable > 0 {
		fmt.Fprintln(os.Stderr, "restore verification found missing, corrupt, unavailable, or un-decryptable evidence; do not enable complaint intake")
		return 2
	}
	return 0
}
