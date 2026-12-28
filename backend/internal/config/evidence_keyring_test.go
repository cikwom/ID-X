package config

import (
	"encoding/base64"
	"fmt"
	"testing"
)

func TestEvidenceEncryptionKeyringLoadsOldAndActiveKeys(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "filesystem")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "/tmp/id-x-keyring-quarantine")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "/tmp/id-x-keyring-clean")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	oldKey := make([]byte, 32)
	activeKey := make([]byte, 32)
	for i := range oldKey { oldKey[i] = byte(i + 1); activeKey[i] = byte(i + 51) }
	encoded := fmt.Sprintf(`{"1":%q,"2":%q}`, base64.StdEncoding.EncodeToString(oldKey), base64.StdEncoding.EncodeToString(activeKey))
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEYS", encoded)
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION", "2")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", "")
	t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", "")

	cfg, err := Load()
	if err != nil { t.Fatal(err) }
	if cfg.EvidenceEncryptionKeyVersion != 2 || len(cfg.EvidenceEncryptionKeys) != 2 {
		t.Fatalf("unexpected evidence keyring metadata: active=%d key_count=%d", cfg.EvidenceEncryptionKeyVersion, len(cfg.EvidenceEncryptionKeys))
	}
	if string(cfg.EvidenceEncryptionKey) != string(activeKey) ||
		string(cfg.EvidenceEncryptionKeys[1]) != string(oldKey) ||
		string(cfg.EvidenceEncryptionKeys[2]) != string(activeKey) {
		t.Fatal("loaded evidence keyring does not preserve old and active key material")
	}
}

func TestEvidenceEncryptionKeyringRejectsInvalidOrAmbiguousSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test")
	t.Setenv("ID_X_EVIDENCE_STORAGE_ENABLED", "true")
	t.Setenv("ID_X_EVIDENCE_STORAGE_BACKEND", "filesystem")
	t.Setenv("ID_X_EVIDENCE_QUARANTINE_ROOT", "/tmp/id-x-keyring-quarantine")
	t.Setenv("ID_X_EVIDENCE_CLEAN_ROOT", "/tmp/id-x-keyring-clean")
	t.Setenv("ID_X_EVIDENCE_CLAMAV_ADDRESS", "127.0.0.1:3310")
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	valid := base64.StdEncoding.EncodeToString(key)
	cases := []struct { name, ring, active, legacyKey, legacyVersion string }{
		{"malformed JSON", "{not-json", "1", "", ""},
		{"zero version", `{"0":"`+valid+`"}`, "1", "", ""},
		{"invalid key length", `{"1":"c2hvcnQ="}`, "1", "", ""},
		{"active version missing", `{"1":"`+valid+`"}`, "2", "", ""},
		{"active version rollback", `{"1":"`+valid+`","2":"`+valid+`"}`, "1", "", ""},
		{"duplicate key material", `{"1":"`+valid+`","2":"`+valid+`"}`, "2", "", ""},
		{"ambiguous legacy key", `{"1":"`+valid+`"}`, "1", valid, "1"},
		{"duplicate numeric versions", `{"1":"`+valid+`","01":"`+valid+`"}`, "1", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEYS", tc.ring)
			t.Setenv("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION", tc.active)
			t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY", tc.legacyKey)
			t.Setenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION", tc.legacyVersion)
			if _, err := Load(); err == nil {
				t.Fatal("invalid or ambiguous evidence keyring configuration should be rejected")
			}
		})
	}
}
