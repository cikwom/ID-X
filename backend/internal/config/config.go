package config

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL             string
	Port                    string
	ComplaintEncryptionKey []byte
	ComplaintIntakeEnabled bool
	RateLimitHMACKey       []byte
	EvidenceStorageEnabled bool
	EvidenceEncryptionKey []byte
	EvidenceEncryptionKeyVersion uint32
}

func Load() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	intakeEnabledValue := strings.ToLower(strings.TrimSpace(os.Getenv("ID_X_COMPLAINT_INTAKE_ENABLED")))
	if intakeEnabledValue != "" && intakeEnabledValue != "true" && intakeEnabledValue != "false" {
		return Config{}, fmt.Errorf("ID_X_COMPLAINT_INTAKE_ENABLED must be true or false")
	}
	complaintIntakeEnabled := intakeEnabledValue == "true"

	key := strings.TrimSpace(os.Getenv("ID_X_COMPLAINT_ENCRYPTION_KEY"))
	var complaintEncryptionKey []byte
	if key != "" {
		decoded, err := base64.StdEncoding.DecodeString(key)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("ID_X_COMPLAINT_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
		}
		complaintEncryptionKey = decoded
	}
	if complaintIntakeEnabled && len(complaintEncryptionKey) != 32 {
		return Config{}, fmt.Errorf("complaint intake requires ID_X_COMPLAINT_ENCRYPTION_KEY")
	}

	rateLimitKeyValue := strings.TrimSpace(os.Getenv("ID_X_RATE_LIMIT_HMAC_KEY"))
	var rateLimitHMACKey []byte
	if rateLimitKeyValue != "" {
		decoded, err := base64.StdEncoding.DecodeString(rateLimitKeyValue)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("ID_X_RATE_LIMIT_HMAC_KEY must be base64-encoded 32-byte key material")
		}
		rateLimitHMACKey = decoded
	}
	if complaintIntakeEnabled && len(rateLimitHMACKey) != 32 {
		return Config{}, fmt.Errorf("complaint intake requires ID_X_RATE_LIMIT_HMAC_KEY")
	}
	if len(complaintEncryptionKey) == 32 && len(rateLimitHMACKey) == 32 && bytes.Equal(complaintEncryptionKey, rateLimitHMACKey) {
		return Config{}, fmt.Errorf("ID_X_RATE_LIMIT_HMAC_KEY must be different from the complaint encryption key")
	}


	evidenceStorageValue := strings.ToLower(strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_STORAGE_ENABLED")))
	if evidenceStorageValue != "" && evidenceStorageValue != "true" && evidenceStorageValue != "false" {
		return Config{}, fmt.Errorf("ID_X_EVIDENCE_STORAGE_ENABLED must be true or false")
	}
	evidenceStorageEnabled := evidenceStorageValue == "true"

	evidenceKeyValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_ENCRYPTION_KEY"))
	var evidenceEncryptionKey []byte
	if evidenceKeyValue != "" {
		decoded, err := base64.StdEncoding.DecodeString(evidenceKeyValue)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
		}
		evidenceEncryptionKey = decoded
	}
	versionValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION"))
	var evidenceEncryptionKeyVersion uint64
	if versionValue != "" {
		parsed, err := strconv.ParseInt(versionValue, 10, 32)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION must be a positive signed 32-bit integer")
		}
		evidenceEncryptionKeyVersion = uint64(parsed)
	} else if len(evidenceEncryptionKey) > 0 && !evidenceStorageEnabled {
		evidenceEncryptionKeyVersion = 1
	}
	if evidenceStorageEnabled && len(evidenceEncryptionKey) != 32 {
		return Config{}, fmt.Errorf("evidence storage requires ID_X_EVIDENCE_ENCRYPTION_KEY")
	}
	if evidenceStorageEnabled && evidenceEncryptionKeyVersion == 0 {
		return Config{}, fmt.Errorf("evidence storage requires ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION")
	}
	if len(evidenceEncryptionKey) == 32 && len(complaintEncryptionKey) == 32 && bytes.Equal(evidenceEncryptionKey, complaintEncryptionKey) {
		return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY must be different from the complaint encryption key")
	}
	if len(evidenceEncryptionKey) == 32 && len(rateLimitHMACKey) == 32 && bytes.Equal(evidenceEncryptionKey, rateLimitHMACKey) {
		return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY must be different from the rate-limit HMAC key")
	}

	return Config{
		DatabaseURL:            databaseURL,
		Port:                   port,
		ComplaintEncryptionKey: complaintEncryptionKey,
		ComplaintIntakeEnabled: complaintIntakeEnabled,
		RateLimitHMACKey:       rateLimitHMACKey,
		EvidenceStorageEnabled: evidenceStorageEnabled,
		EvidenceEncryptionKey: evidenceEncryptionKey,
		EvidenceEncryptionKeyVersion: uint32(evidenceEncryptionKeyVersion),
	}, nil
}
