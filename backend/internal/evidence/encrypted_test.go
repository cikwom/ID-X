package evidence

import (
	"bytes"
	"crypto/sha256"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func testEvidenceKey() []byte {
	key := make([]byte, 32)
	for i := range key { key[i] = byte(i + 1) }
	return key
}

func TestEncryptedStoreEncryptsAtRestAndStreamsPlaintextBack(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "encrypted"))
	if err != nil { t.Fatal(err) }
	store, err := NewEncryptedStore(raw, testEvidenceKey(), 7)
	if err != nil { t.Fatal(err) }
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("SENSITIVE_EVIDENCE_CONTENT"), 5000)...)
	key, _ := NewObjectKey()
	info, err := store.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	if info.Size != int64(len(payload)) || info.MediaType != "application/pdf" {
		t.Fatalf("unexpected plaintext metadata: %+v", info)
	}
	rawFile, err := raw.OpenRaw(context.Background(), key)
	if err != nil { t.Fatal(err) }
	ciphertext, err := io.ReadAll(rawFile)
	_ = rawFile.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(ciphertext, []byte("SENSITIVE_EVIDENCE_CONTENT")) || bytes.HasPrefix(ciphertext, []byte("%PDF-")) {
		t.Fatal("evidence plaintext is present in the backing storage")
	}
	if !bytes.HasPrefix(ciphertext, encryptedEvidenceMagic) {
		t.Fatal("encrypted evidence format header is missing")
	}
	opened, err := store.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	plaintext, err := io.ReadAll(opened)
	_ = opened.Close()
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(plaintext, payload) {
		t.Fatal("decrypted evidence does not match original bytes")
	}
}

func TestEncryptedStoreRejectsWrongKeyVersionAndTampering(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "encrypted"))
	if err != nil { t.Fatal(err) }
	store, err := NewEncryptedStore(raw, testEvidenceKey(), 3)
	if err != nil { t.Fatal(err) }
	key, _ := NewObjectKey()
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("integrity"), 100)...)
	if _, err := store.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes); err != nil { t.Fatal(err) }

	wrongKey := testEvidenceKey()
	wrongKey[0] ^= 0xff
	wrongStore, _ := NewEncryptedStore(raw, wrongKey, 3)
	wrongReader, err := wrongStore.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	if _, err := io.ReadAll(wrongReader); err == nil {
		t.Fatal("wrong encryption key must not decrypt evidence")
	}
	_ = wrongReader.Close()

	wrongVersionStore, _ := NewEncryptedStore(raw, testEvidenceKey(), 4)
	versionReader, err := wrongVersionStore.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	if _, err := io.ReadAll(versionReader); err == nil {
		t.Fatal("wrong key version must not decrypt evidence")
	}
	_ = versionReader.Close()

	objectPath, _ := raw.objectPath(key)
	stored, err := os.ReadFile(objectPath)
	if err != nil { t.Fatal(err) }
	stored[len(encryptedEvidenceMagic)+4+4+12] ^= 0x80
	if err := os.WriteFile(objectPath, stored, 0600); err != nil { t.Fatal(err) }
	tamperedReader, err := store.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	if _, err := io.ReadAll(tamperedReader); err == nil {
		t.Fatal("tampered evidence must fail authenticated decryption")
	}
	_ = tamperedReader.Close()
}

func TestEncryptedStoreRejectsInvalidConfigurationAndUnsupportedFiles(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "encrypted"))
	if err != nil { t.Fatal(err) }
	if _, err := NewEncryptedStore(raw, []byte("short"), 1); err == nil {
		t.Fatal("expected invalid encryption key length to be rejected")
	}
	if _, err := NewEncryptedStore(raw, testEvidenceKey(), 0); err == nil {
		t.Fatal("expected zero key version to be rejected")
	}
	store, _ := NewEncryptedStore(raw, testEvidenceKey(), 1)
	key, _ := NewObjectKey()
	if _, err := store.Put(context.Background(), key, bytes.NewReader([]byte("not a supported file")), MaxEvidenceBytes); err == nil {
		t.Fatal("unsupported evidence must not be encrypted and stored")
	}
	if _, err := raw.OpenRaw(context.Background(), key); !os.IsNotExist(err) {
		t.Fatalf("failed encryption must not leave a partial object: %v", err)
	}
}


func TestEncryptedStoreRejectsTruncatedAuthenticatedFooter(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "encrypted"))
	if err != nil { t.Fatal(err) }
	store, err := NewEncryptedStore(raw, testEvidenceKey(), 9)
	if err != nil { t.Fatal(err) }
	key, _ := NewObjectKey()
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("footer integrity"), 300)...)
	if _, err := store.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes); err != nil { t.Fatal(err) }
	objectPath, _ := raw.objectPath(key)
	stored, err := os.ReadFile(objectPath)
	if err != nil { t.Fatal(err) }
	if len(stored) < 2 { t.Fatal("encrypted object unexpectedly short") }
	if err := os.WriteFile(objectPath, stored[:len(stored)-1], 0600); err != nil { t.Fatal(err) }
	reader, err := store.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	plaintext, readErr := io.ReadAll(reader)
	_ = reader.Close()
	if readErr == nil {
		t.Fatal("truncated authenticated footer must be rejected")
	}
	if !bytes.Equal(plaintext, payload) {
		t.Fatal("truncated evidence should not be accepted as a complete object")
	}
}


func newTestEncryptedStore(t *testing.T, root string) (*EncryptedStore, *FileStore) {
	t.Helper()
	raw, err := NewFileStore(root)
	if err != nil { t.Fatal(err) }
	store, err := NewEncryptedStore(raw, testEvidenceKey(), 1)
	if err != nil { t.Fatal(err) }
	return store, raw
}


func TestMaxStoredEvidenceBytesIncludesHeaderChunksAndAuthenticatedFooter(t *testing.T) {
	expected := MaxEvidenceBytes + maxEvidenceChunks*(4+12+16) +
		int64(len(encryptedEvidenceMagic)+4) + int64(4+12+16+sha256.Size+16)
	if MaxStoredEvidenceBytes != expected {
		t.Fatalf("stored evidence bound = %d, want %d", MaxStoredEvidenceBytes, expected)
	}
}
