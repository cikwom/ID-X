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
	ComplaintEncryptionKey  []byte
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


	key := strings.TrimSpace(os.Getenv("ID_X_COMPLAINT_ENCRYPTION_KEY"))
	var complaintEncryptionKey []byte
	if key != "" {
		decoded, err := base64.StdEncoding.DecodeString(key)
		if err != nil || len(decoded) != 32 {
			return Config{}, fmt.Errorf("ID_X_COMPLAINT_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
		}
		complaintEncryptionKey = decoded
	}

	return Config{
		DatabaseURL:            databaseURL,
		Port:                   port,
		ComplaintEncryptionKey: complaintEncryptionKey,
	}, nil
}
