package complaints

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

const KeyVersion int16 = 1

type Cipher struct {
	aead cipher.AEAD
}

func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, errors.New("complaint encryption key must be exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create complaint encryption cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create complaint encryption mode: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt returns nonce || authenticated ciphertext. The complaint ID and field
// name are bound as additional authenticated data to prevent ciphertext swaps.
func (c *Cipher) Encrypt(complaintID, field, plaintext string) ([]byte, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("complaint encryption is unavailable")
	}
	if complaintID == "" || field == "" || plaintext == "" {
		return nil, errors.New("complaint encryption requires a record, field, and value")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate complaint encryption nonce: %w", err)
	}
	aad := []byte("id-x:complaint:v1:" + complaintID + ":" + field)
	sealed := c.aead.Seal(nil, nonce, []byte(plaintext), aad)
	return append(nonce, sealed...), nil
}

// Decrypt is provided for authorised future case workflows and test coverage.
// Callers must enforce case permissions and audit every decryption.
func (c *Cipher) Decrypt(complaintID, field string, ciphertext []byte) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("complaint encryption is unavailable")
	}
	if complaintID == "" || field == "" || len(ciphertext) <= c.aead.NonceSize() {
		return "", errors.New("invalid complaint ciphertext")
	}
	nonce := ciphertext[:c.aead.NonceSize()]
	sealed := ciphertext[c.aead.NonceSize():]
	aad := []byte("id-x:complaint:v1:" + complaintID + ":" + field)
	plaintext, err := c.aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return "", errors.New("complaint ciphertext authentication failed")
	}
	return string(plaintext), nil
}
