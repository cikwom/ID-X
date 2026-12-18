package adminauth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	totpPeriodSeconds = 30
	totpDigits        = 6
	recoveryCodeCount = 10
)

type mfaCipher struct {
	aead cipher.AEAD
}

func newMFACipher(key []byte) (*mfaCipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("MFA encryption key must contain exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create MFA AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create MFA GCM cipher: %w", err)
	}
	return &mfaCipher{aead: aead}, nil
}

func (c *mfaCipher) encrypt(userID, secret string) ([]byte, error) {
	if c == nil || userID == "" || secret == "" {
		return nil, fmt.Errorf("MFA encryption is not configured")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate MFA nonce: %w", err)
	}
	aad := []byte("id-x-admin-mfa:v1:" + userID)
	sealed := c.aead.Seal(nil, nonce, []byte(secret), aad)
	return append(nonce, sealed...), nil
}

func (c *mfaCipher) decrypt(userID string, ciphertext []byte) (string, error) {
	if c == nil || userID == "" || len(ciphertext) < c.aead.NonceSize()+c.aead.Overhead() {
		return "", fmt.Errorf("MFA ciphertext is unavailable")
	}
	nonce := ciphertext[:c.aead.NonceSize()]
	sealed := ciphertext[c.aead.NonceSize():]
	aad := []byte("id-x-admin-mfa:v1:" + userID)
	plaintext, err := c.aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return "", fmt.Errorf("decrypt MFA secret: %w", err)
	}
	return string(plaintext), nil
}

func generateTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate TOTP secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

func totpCode(secret string, step uint64) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) < 16 {
		return "", fmt.Errorf("invalid TOTP secret")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], step)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	modulus := uint32(1)
	for i := 0; i < totpDigits; i++ {
		modulus *= 10
	}
	return fmt.Sprintf("%0*d", totpDigits, value%modulus), nil
}

func verifyTOTP(secret, code string, now time.Time) (uint64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	current := uint64(now.Unix() / totpPeriodSeconds)
	for delta := int64(-1); delta <= 1; delta++ {
		if delta < 0 && current == 0 {
			continue
		}
		step := uint64(int64(current) + delta)
		expected, err := totpCode(secret, step)
		if err == nil && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func totpProvisioningURI(secret, email string) string {
	label := url.PathEscape("ID-X:" + email)
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", "ID-X")
	query.Set("algorithm", "SHA1")
	query.Set("digits", strconv.Itoa(totpDigits))
	query.Set("period", strconv.Itoa(totpPeriodSeconds))
	return "otpauth://totp/" + label + "?" + query.Encode()
}

func generateRecoveryCodes(count int) ([]string, [][]byte, error) {
	codes := make([]string, 0, count)
	hashes := make([][]byte, 0, count)
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	for i := 0; i < count; i++ {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, fmt.Errorf("generate MFA recovery code: %w", err)
		}
		normalized := encoding.EncodeToString(raw)
		code := normalized[:5] + "-" + normalized[5:10] + "-" + normalized[10:15] + "-" + normalized[15:20] + "-" + normalized[20:]
		digest := sha256.Sum256([]byte(normalized))
		codes = append(codes, code)
		hashes = append(hashes, append([]byte(nil), digest[:]...))
	}
	return codes, hashes, nil
}

func hashRecoveryCode(code string) ([]byte, bool) {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	if len(normalized) != 26 {
		return nil, false
	}
	for _, r := range normalized {
		if !(r >= 'A' && r <= 'Z') && !(r >= '2' && r <= '7') {
			return nil, false
		}
	}
	digest := sha256.Sum256([]byte(normalized))
	return append([]byte(nil), digest[:]...), true
}
