package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL             string
	Port                    string
	ComplaintEncryptionKey []byte
	ComplaintIntakeEnabled bool
	RateLimitHMACKey       []byte
	EvidenceStorageEnabled bool
	EvidenceEncryptionKey []byte
	EvidenceEncryptionKeys map[uint32][]byte
	EvidenceEncryptionKeyVersion uint32
	EvidenceQuarantineRoot string
	EvidenceCleanRoot string
	EvidenceClamAVAddress string
	EvidenceScannerTimeout time.Duration
	EvidenceClamAVMaxSignatureAge time.Duration
	EvidenceStorageBackend string
	EvidenceS3Endpoint string
	EvidenceS3Region string
	EvidenceS3QuarantineBucket string
	EvidenceS3CleanBucket string
	EvidenceS3AccessKey string
	EvidenceS3SecretKey string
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
	versionValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION"))
	keyringValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_ENCRYPTION_KEYS"))
	activeVersionValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION"))
	var evidenceEncryptionKey []byte
	var evidenceEncryptionKeys = make(map[uint32][]byte)
	var evidenceEncryptionKeyVersion uint32

	if keyringValue != "" {
		if evidenceKeyValue != "" || versionValue != "" {
			return Config{}, fmt.Errorf("use either ID_X_EVIDENCE_ENCRYPTION_KEYS with ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION or the legacy single-key variables, not both")
		}
		if activeVersionValue == "" {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION is required with an evidence keyring")
		}
		var encodedKeys map[string]string
		if err := json.Unmarshal([]byte(keyringValue), &encodedKeys); err != nil || len(encodedKeys) == 0 || len(encodedKeys) > 32 {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEYS must be a JSON object mapping 1 to 32 positive versions to base64 32-byte keys")
		}
		for versionText, encodedKey := range encodedKeys {
			parsed, err := strconv.ParseUint(versionText, 10, 31)
			if err != nil || parsed == 0 {
				return Config{}, fmt.Errorf("evidence keyring versions must be positive signed 32-bit integers")
			}
			key, err := base64.StdEncoding.DecodeString(encodedKey)
			if err != nil || len(key) != 32 {
				return Config{}, fmt.Errorf("every evidence keyring value must be base64-encoded 32-byte key material")
			}
			version := uint32(parsed)
			if _, exists := evidenceEncryptionKeys[version]; exists {
				return Config{}, fmt.Errorf("evidence keyring contains duplicate numeric key versions")
			}
			evidenceEncryptionKeys[version] = key
		}
		parsedActive, err := strconv.ParseUint(activeVersionValue, 10, 31)
		if err != nil || parsedActive == 0 {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION must be a positive 32-bit integer")
		}
		for version, key := range evidenceEncryptionKeys {
			for otherVersion, otherKey := range evidenceEncryptionKeys {
				if version < otherVersion && bytes.Equal(key, otherKey) {
					return Config{}, fmt.Errorf("evidence keyring versions must contain distinct key material")
				}
			}
		}
		evidenceEncryptionKeyVersion = uint32(parsedActive)
		var highestVersion uint32
		for version := range evidenceEncryptionKeys { if version > highestVersion { highestVersion = version } }
		if evidenceEncryptionKeyVersion != highestVersion {
			return Config{}, fmt.Errorf("active evidence encryption key version must be the highest version in the keyring")
		}
		var ok bool
		evidenceEncryptionKey, ok = evidenceEncryptionKeys[evidenceEncryptionKeyVersion]
		if !ok {
			return Config{}, fmt.Errorf("active evidence encryption key version is missing from ID_X_EVIDENCE_ENCRYPTION_KEYS")
		}
	} else {
		if activeVersionValue != "" {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION requires ID_X_EVIDENCE_ENCRYPTION_KEYS")
		}
		if evidenceKeyValue != "" {
			decoded, err := base64.StdEncoding.DecodeString(evidenceKeyValue)
			if err != nil || len(decoded) != 32 {
				return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY must be base64-encoded 32-byte key material")
			}
			evidenceEncryptionKey = decoded
		}
		if versionValue != "" {
			parsed, err := strconv.ParseUint(versionValue, 10, 31)
			if err != nil || parsed == 0 {
				return Config{}, fmt.Errorf("ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION must be a positive 32-bit integer")
			}
			evidenceEncryptionKeyVersion = uint32(parsed)
		} else if len(evidenceEncryptionKey) > 0 && !evidenceStorageEnabled {
			evidenceEncryptionKeyVersion = 1
		}
		if len(evidenceEncryptionKey) == 32 && evidenceEncryptionKeyVersion > 0 {
			evidenceEncryptionKeys[evidenceEncryptionKeyVersion] = append([]byte(nil), evidenceEncryptionKey...)
		}
	}

	if evidenceStorageEnabled && len(evidenceEncryptionKeys) == 0 {
		return Config{}, fmt.Errorf("evidence storage requires ID_X_EVIDENCE_ENCRYPTION_KEY or an ID_X_EVIDENCE_ENCRYPTION_KEYS keyring")
	}
	if evidenceStorageEnabled && evidenceEncryptionKeyVersion == 0 {
		return Config{}, fmt.Errorf("evidence storage requires an active evidence encryption key version")
	}
	for _, key := range evidenceEncryptionKeys {
		if len(complaintEncryptionKey) == 32 && bytes.Equal(key, complaintEncryptionKey) {
			return Config{}, fmt.Errorf("every evidence encryption key must be different from the complaint encryption key")
		}
		if len(rateLimitHMACKey) == 32 && bytes.Equal(key, rateLimitHMACKey) {
			return Config{}, fmt.Errorf("every evidence encryption key must be different from the rate-limit HMAC key")
		}
	}

	evidenceStorageBackend := strings.ToLower(strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_STORAGE_BACKEND")))
	if evidenceStorageBackend == "" { evidenceStorageBackend = "filesystem" }
	if evidenceStorageBackend != "filesystem" && evidenceStorageBackend != "s3" {
		return Config{}, fmt.Errorf("ID_X_EVIDENCE_STORAGE_BACKEND must be filesystem or s3")
	}
	var evidenceQuarantineRoot, evidenceCleanRoot, evidenceClamAVAddress string
	var evidenceS3Endpoint, evidenceS3Region, evidenceS3QuarantineBucket, evidenceS3CleanBucket, evidenceS3AccessKey, evidenceS3SecretKey string
	evidenceScannerTimeout := 30 * time.Second
	evidenceClamAVMaxSignatureAge := 48 * time.Hour
	if evidenceStorageEnabled {
		if evidenceStorageBackend == "filesystem" {
			var pathErr error
			evidenceQuarantineRoot, pathErr = requiredAbsolutePath("ID_X_EVIDENCE_QUARANTINE_ROOT")
			if pathErr != nil { return Config{}, pathErr }
			evidenceCleanRoot, pathErr = requiredAbsolutePath("ID_X_EVIDENCE_CLEAN_ROOT")
			if pathErr != nil { return Config{}, pathErr }
			if pathsOverlap(evidenceQuarantineRoot, evidenceCleanRoot) {
				return Config{}, fmt.Errorf("evidence quarantine and clean storage roots must be separate, non-overlapping directories")
			}
		} else {
			evidenceS3Endpoint = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_ENDPOINT"))
			evidenceS3Region = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_REGION"))
			evidenceS3QuarantineBucket = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_QUARANTINE_BUCKET"))
			evidenceS3CleanBucket = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_CLEAN_BUCKET"))
			evidenceS3AccessKey = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_ACCESS_KEY"))
			evidenceS3SecretKey = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_S3_SECRET_KEY"))
			if err := validateS3StorageSettings(evidenceS3Endpoint, evidenceS3Region, evidenceS3QuarantineBucket, evidenceS3CleanBucket, evidenceS3AccessKey, evidenceS3SecretKey); err != nil {
				return Config{}, err
			}
		}
		evidenceClamAVAddress = strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_CLAMAV_ADDRESS"))
		if !privateClamAVAddress(evidenceClamAVAddress) {
			return Config{}, fmt.Errorf("ID_X_EVIDENCE_CLAMAV_ADDRESS must be a private IP address and TCP port")
		}
		if timeoutValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_SCANNER_TIMEOUT_SECONDS")); timeoutValue != "" {
			seconds, parseErr := strconv.Atoi(timeoutValue)
			if parseErr != nil || seconds < 1 || seconds > 120 {
				return Config{}, fmt.Errorf("ID_X_EVIDENCE_SCANNER_TIMEOUT_SECONDS must be between 1 and 120")
			}
			evidenceScannerTimeout = time.Duration(seconds) * time.Second
		}
		if maxAgeValue := strings.TrimSpace(os.Getenv("ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS")); maxAgeValue != "" {
			hours, parseErr := strconv.Atoi(maxAgeValue)
			if parseErr != nil || hours < 1 || hours > 720 {
				return Config{}, fmt.Errorf("ID_X_EVIDENCE_CLAMAV_MAX_SIGNATURE_AGE_HOURS must be between 1 and 720")
			}
			evidenceClamAVMaxSignatureAge = time.Duration(hours) * time.Hour
		}
	}

	return Config{
		DatabaseURL:            databaseURL,
		Port:                   port,
		ComplaintEncryptionKey: complaintEncryptionKey,
		ComplaintIntakeEnabled: complaintIntakeEnabled,
		RateLimitHMACKey:       rateLimitHMACKey,
		EvidenceStorageEnabled: evidenceStorageEnabled,
		EvidenceEncryptionKey: evidenceEncryptionKey,
		EvidenceEncryptionKeys: evidenceEncryptionKeys,
		EvidenceEncryptionKeyVersion: uint32(evidenceEncryptionKeyVersion),
		EvidenceQuarantineRoot: evidenceQuarantineRoot,
		EvidenceCleanRoot: evidenceCleanRoot,
		EvidenceClamAVAddress: evidenceClamAVAddress,
		EvidenceScannerTimeout: evidenceScannerTimeout,
		EvidenceClamAVMaxSignatureAge: evidenceClamAVMaxSignatureAge,
		EvidenceStorageBackend: evidenceStorageBackend,
		EvidenceS3Endpoint: evidenceS3Endpoint,
		EvidenceS3Region: evidenceS3Region,
		EvidenceS3QuarantineBucket: evidenceS3QuarantineBucket,
		EvidenceS3CleanBucket: evidenceS3CleanBucket,
		EvidenceS3AccessKey: evidenceS3AccessKey,
		EvidenceS3SecretKey: evidenceS3SecretKey,
	}, nil
}


func validateS3StorageSettings(endpoint, region, quarantineBucket, cleanBucket, accessKey, secretKey string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || !parsed.IsAbs() || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return fmt.Errorf("ID_X_EVIDENCE_S3_ENDPOINT must be an absolute origin URL without credentials, path, query, or fragment")
	}
	if parsed.Scheme != "https" {
		host := strings.Trim(parsed.Hostname(), "[]")
		ip := net.ParseIP(host)
		if parsed.Scheme != "http" || !(strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())) {
			return fmt.Errorf("ID_X_EVIDENCE_S3_ENDPOINT must use HTTPS (HTTP is allowed only on loopback for local development)")
		}
	}
	if region == "" || len(region) > 64 {
		return fmt.Errorf("ID_X_EVIDENCE_S3_REGION is required")
	}
	validBucket := func(bucket string) bool {
		if len(bucket) < 3 || len(bucket) > 63 || bucket != strings.ToLower(bucket) ||
			strings.Contains(bucket, "..") || strings.Contains(bucket, ".-") || strings.Contains(bucket, "-.") ||
			net.ParseIP(bucket) != nil {
			return false
		}
		for i, r := range bucket {
			allowed := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-'
			if !allowed || (i == 0 || i == len(bucket)-1) && (r == '.' || r == '-') { return false }
		}
		return true
	}
	if !validBucket(quarantineBucket) || !validBucket(cleanBucket) || quarantineBucket == cleanBucket {
		return fmt.Errorf("ID_X_EVIDENCE_S3_QUARANTINE_BUCKET and ID_X_EVIDENCE_S3_CLEAN_BUCKET must be valid, distinct bucket names")
	}
	if strings.TrimSpace(accessKey) == "" || strings.TrimSpace(secretKey) == "" {
		return fmt.Errorf("S3-compatible evidence storage requires ID_X_EVIDENCE_S3_ACCESS_KEY and ID_X_EVIDENCE_S3_SECRET_KEY")
	}
	return nil
}

func requiredAbsolutePath(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" || !filepath.IsAbs(value) {
		return "", fmt.Errorf("%s must be an absolute private directory path", name)
	}
	return filepath.Clean(value), nil
}

func pathsOverlap(first, second string) bool {
	contains := func(parent, child string) bool {
		relative, err := filepath.Rel(parent, child)
		if err != nil { return true }
		return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
	}
	return contains(first, second) || contains(second, first)
}

func privateClamAVAddress(value string) bool {
	host, port, err := net.SplitHostPort(value)
	if err != nil || strings.TrimSpace(host) == "" { return false }
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 { return false }
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
