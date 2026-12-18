package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL             string
	Port                    string
	ComplaintEncryptionKey []byte
	ComplaintIntakeEnabled bool
	AdminMFAEncryptionKey []byte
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

	mfaKeyValue := strings.TrimSpace(os.Getenv("ID_X_ADMIN_MFA_ENCRYPTION_KEY"))
	var adminMFAEncryptionKey []byte
	if mfaKeyValue != "" {
		decoded, err := base64.StdEncoding.DecodeString(mfaKeyValue)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("ID_X_ADMIN_MFA_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
		}
		adminMFAEncryptionKey = decoded
	}

	return Config{
		DatabaseURL:            databaseURL,
		Port:                   port,
		ComplaintEncryptionKey: complaintEncryptionKey,
		ComplaintIntakeEnabled: complaintIntakeEnabled,
		AdminMFAEncryptionKey: adminMFAEncryptionKey,
	}, nil
}
