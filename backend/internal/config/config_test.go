package config

import (
	"encoding/base64"
	"path/filepath"
	"testing"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PORT", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected DATABASE_URL to be required")
	}
}

func TestLoadUsesDefaultPort(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/id_x")
	t.Setenv("PORT", "")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "")
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", "")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8080" {
		t.Fatalf("expected default port 8080, got %q", cfg.Port)
	}
}

func TestLoadComplaintEncryptionKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("PORT", "")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ComplaintEncryptionKey) != 0 {
		t.Fatal("complaint encryption key should be optional for directory-only operation")
	}

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	rateLimitKey := make([]byte, 32)
	for i := range rateLimitKey {
		rateLimitKey[i] = byte(255 - i)
	}
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", base64.StdEncoding.EncodeToString(rateLimitKey))
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if string(cfg.ComplaintEncryptionKey) != string(key) {
		t.Fatal("decoded complaint encryption key does not match")
	}
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ComplaintIntakeEnabled {
		t.Fatal("complaint intake should be enabled only when explicitly configured")
	}
	if string(cfg.RateLimitHMACKey) != string(rateLimitKey) {
		t.Fatal("decoded rate-limit HMAC key does not match")
	}
}

func TestLoadRejectsInvalidComplaintEncryptionKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", "not-base64!")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid complaint encryption key to be rejected")
	}
}

func TestLoadRejectsEnabledComplaintIntakeWithoutKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected enabled complaint intake without an encryption key to be rejected")
	}
}


func TestLoadRejectsEnabledComplaintIntakeWithoutRateLimitKey(t *testing.T) {
	key := make([]byte, 32)
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "true")
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected enabled complaint intake without a rate-limit HMAC key to be rejected")
	}
}

func TestLoadRejectsInvalidRateLimitKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "false")
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", "not-base64!")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid rate-limit HMAC key to be rejected")
	}
}

func TestLoadRejectsReusedComplaintEncryptionKey(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	encoded := base64.StdEncoding.EncodeToString(key)
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", encoded)
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", encoded)
	t.Setenv("ID_X_COMPLAINT_INTAKE_ENABLED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected encryption and rate-limit keys to be independent")
	}
}


func TestEvidenceStorageIsDisabledWithoutExplicitConfiguration(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "")
	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if cfg.EvidenceStorageEnabled || len(cfg.EvidenceEncryptionKey) != 0 || cfg.EvidenceEncryptionKeyVersion != 0 {
		t.Fatalf("evidence storage must remain disabled by default: %+v", cfg)
	}
}

func TestEvidenceStorageRequiresDedicatedKeyAndVersion(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "")
	if _, err := Load(); err == nil {
		t.Fatal("enabled evidence storage must require its encryption key")
	}

	key := make([]byte, 32)
	for i := range key { key[i] = byte(100 + i) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	if _, err := Load(); err == nil {
		t.Fatal("enabled evidence storage must require an explicit key version")
	}
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "7")
	root := t.TempDir()
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", filepath.Join(root, "quarantine"))
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", filepath.Join(root, "clean"))
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if !cfg.EvidenceStorageEnabled || cfg.EvidenceEncryptionKeyVersion != 7 || string(cfg.EvidenceEncryptionKey) != string(key) {
		t.Fatalf("evidence encryption configuration was not loaded correctly: %+v", cfg)
	}
}

func TestEvidenceStorageRejectsInvalidKeyAndVersion(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "false")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", "not-base64!")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "1")
	if _, err := Load(); err == nil { t.Fatal("invalid evidence encryption key must be rejected") }

	key := make([]byte, 32)
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	for _, version := range []string{"0", "-1", "not-a-number", "2147483648", "4294967296"} {
		t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", version)
		if _, err := Load(); err == nil {
			t.Fatalf("invalid evidence key version %q must be rejected", version)
		}
	}
}


func TestEvidenceEncryptionKeyMustBeSeparateFromOtherSecrets(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "false")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "1")
	evidenceKey := make([]byte, 32)
	complaintKey := make([]byte, 32)
	rateLimitKey := make([]byte, 32)
	for i := range evidenceKey {
		evidenceKey[i] = byte(i + 10)
		complaintKey[i] = byte(i + 40)
		rateLimitKey[i] = byte(i + 70)
	}
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(evidenceKey))
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(evidenceKey))
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", base64.StdEncoding.EncodeToString(rateLimitKey))
	if _, err := Load(); err == nil {
		t.Fatal("evidence encryption key must not reuse complaint encryption key")
	}
	t.Setenv("ID_X_COMPLAINT_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(complaintKey))
	t.Setenv("ID_X_RATE_LIMIT_HMAC_KEY", base64.StdEncoding.EncodeToString(evidenceKey))
	if _, err := Load(); err == nil {
		t.Fatal("evidence encryption key must not reuse rate-limit HMAC key")
	}
}


func TestEvidenceStorageRequiresPrivateRootsAndClamAV(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "2")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "")
	if _, err := Load(); err == nil {
		t.Fatal("enabled evidence storage must require private roots and a private ClamAV address")
	}
}

func TestEvidenceStorageAcceptsSeparatePrivateRootsAndLoopbackScanner(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "2")
	root := t.TempDir()
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", filepath.Join(root, "quarantine"))
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", filepath.Join(root, "clean"))
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	t.Setenv("ID_X_EVIDENCE_SCANNER_TIMEOUT_SECONDS", "45")
	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if !cfg.EvidenceStorageEnabled || cfg.EvidenceScannerTimeout.Seconds() != 45 ||
		cfg.EvidenceClamAVAddress != "127.0.0.1:3310" ||
		cfg.EvidenceQuarantineRoot == cfg.EvidenceCleanRoot {
		t.Fatalf("unexpected evidence storage configuration: %+v", cfg)
	}
}

func TestEvidenceStorageRejectsOverlappingRootsPublicScannerAndBadTimeout(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "2")
	root := t.TempDir()
	quarantine := filepath.Join(root, "quarantine")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", quarantine)
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", filepath.Join(quarantine, "clean"))
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	if _, err := Load(); err == nil { t.Fatal("overlapping evidence roots must be rejected") }

	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", filepath.Join(root, "clean"))
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "8.8.8.8:3310")
	if _, err := Load(); err == nil { t.Fatal("public ClamAV addresses must be rejected") }

	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	t.Setenv("ID_X_EVIDENCE_SCANNER_TIMEOUT_SECONDS", "121")
	if _, err := Load(); err == nil { t.Fatal("scanner timeouts above 120 seconds must be rejected") }
}
