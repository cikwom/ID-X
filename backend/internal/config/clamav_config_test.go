package config

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestClamAVSignatureAgeDefaultsAndCanBeConfigured(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "filesystem")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "1")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "/tmp/id-x-quarantine")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "/tmp/id-x-clean")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS", "")

	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if cfg.EvidenceClamAVMaxSignatureAge != 48*time.Hour {
		t.Fatalf("default ClamAV signature age = %s, want 48h", cfg.EvidenceClamAVMaxSignatureAge)
	}

	t.Setenv("ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS", "24")
	cfg, err = Load()
	if err != nil { t.Fatal(err) }
	if cfg.EvidenceClamAVMaxSignatureAge != 24*time.Hour {
		t.Fatalf("configured ClamAV signature age = %s, want 24h", cfg.EvidenceClamAVMaxSignatureAge)
	}
}

func TestClamAVSignatureAgeRejectsUnsafeLimits(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "filesystem")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "1")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "/tmp/id-x-quarantine")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "/tmp/id-x-clean")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	for _, value := range []string{"0", "-1", "721", "not-a-number"} {
		t.Setenv("ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS", value)
		if _, err := Load(); err == nil {
			t.Errorf("signature age %q should be rejected", value)
		}
	}
}
