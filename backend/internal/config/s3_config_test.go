package config

import (
	"encoding/base64"
	"testing"
)

func TestEvidenceStorageSupportsS3CompatibleBucketsWithoutFilesystemRoots(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "s3")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "3")
	t.Setenv("ID_X_EVIDENCE_S3_ENDPOINT", "https://objects.internal.example")
	t.Setenv("ID_X_EVIDENCE_S3_REGION", "us-east-1")
	t.Setenv("ID_X_EVIDENCE_S3_QUARANTINE_BUCKET", "id-x-quarantine")
	t.Setenv("ID_X_EVIDENCE_S3_CLEAN_BUCKET", "id-x-clean")
	t.Setenv("ID_X_EVIDENCE_S3_ACCESS_KEY", "private-access")
	t.Setenv("ID_X_EVIDENCE_S3_SECRET_KEY", "private-secret")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")

	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if cfg.EvidenceStorageBackend != "s3" || cfg.EvidenceQuarantineRoot != "" || cfg.EvidenceCleanRoot != "" ||
		cfg.EvidenceS3Endpoint != "https://objects.internal.example" ||
		cfg.EvidenceS3QuarantineBucket == cfg.EvidenceS3CleanBucket {
		t.Fatalf("unexpected S3 evidence configuration: %+v", cfg)
	}
}

func TestEvidenceStorageRejectsUnsafeS3Configuration(t *testing.T) {
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	configureS3 := func(endpoint, quarantine, clean, secret string) {
		t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
		t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
		t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "s3")
		t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(key))
		t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "3")
		t.Setenv("ID_X_EVIDENCE_S3_ENDPOINT", endpoint)
		t.Setenv("ID_X_EVIDENCE_S3_REGION", "us-east-1")
		t.Setenv("ID_X_EVIDENCE_S3_QUARANTINE_BUCKET", quarantine)
		t.Setenv("ID_X_EVIDENCE_S3_CLEAN_BUCKET", clean)
		t.Setenv("ID_X_EVIDENCE_S3_ACCESS_KEY", "private-access")
		t.Setenv("ID_X_EVIDENCE_S3_SECRET_KEY", secret)
		t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	}
	cases := []struct { endpoint, quarantine, clean, secret string }{
		{"http://objects.example.com", "id-x-quarantine", "id-x-clean", "private-secret"},
		{"https://objects.example.com/path", "id-x-quarantine", "id-x-clean", "private-secret"},
		{"https://objects.example.com", "same-bucket", "same-bucket", "private-secret"},
		{"https://objects.example.com", "BadBucket", "id-x-clean", "private-secret"},
		{"https://objects.example.com", "id-x-quarantine", "id-x-clean", ""},
	}
	for _, tc := range cases {
		configureS3(tc.endpoint, tc.quarantine, tc.clean, tc.secret)
		if _, err := Load(); err == nil {
			t.Errorf("unsafe S3 configuration should be rejected: %+v", tc)
		}
	}
}
