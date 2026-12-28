package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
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
	if _, err := wrongVersionStore.Open(context.Background(), key); err == nil {
		t.Fatal("wrong key version must be rejected before opening evidence")
	}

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


func TestEncryptedStoreKeyringReadsOldVersionsAndWritesWithActiveVersion(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "keyring"))
	if err != nil { t.Fatal(err) }
	oldKey := testEvidenceKey()
	newKey := append([]byte(nil), oldKey...)
	newKey[0] ^= 0x55
	oldStore, err := NewEncryptedStore(raw, oldKey, 1)
	if err != nil { t.Fatal(err) }
	oldObject := "ab/" + string(bytes.Repeat([]byte("a"), 62))
	oldPayload := append([]byte("%PDF-1.7\n"), []byte("created with key version one")...)
	if _, err := oldStore.Put(context.Background(), oldObject, bytes.NewReader(oldPayload), MaxEvidenceBytes); err != nil { t.Fatal(err) }

	keyring := map[uint32][]byte{1:oldKey, 2:newKey}
	rotated, err := NewEncryptedStoreWithKeyring(raw, keyring, 2)
	if err != nil { t.Fatal(err) }
	if rotated.KeyVersion() != 2 || !rotated.HasKeyVersion(1) || !rotated.HasKeyVersion(2) {
		t.Fatal("rotated store must retain old key and use new active key")
	}
	if got := rotated.KeyVersions(); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("key versions are not sorted: %v", got)
	}
	oldReader, err := rotated.OpenVersion(context.Background(), oldObject, 1)
	if err != nil { t.Fatalf("rotated keyring should decrypt old object: %v", err) }
	oldActual, err := io.ReadAll(oldReader)
	_ = oldReader.Close()
	if err != nil || !bytes.Equal(oldActual, oldPayload) { t.Fatalf("old object decrypt failed: %v", err) }
	if _, err := rotated.OpenVersion(context.Background(), oldObject, 2); err == nil {
		t.Fatal("manifest/header key version mismatch must be rejected")
	}

	newObject := "cd/" + string(bytes.Repeat([]byte("b"), 62))
	newPayload := append([]byte("%PDF-1.7\n"), []byte("created with key version two")...)
	if _, err := rotated.Put(context.Background(), newObject, bytes.NewReader(newPayload), MaxEvidenceBytes); err != nil { t.Fatal(err) }
	rawFile, err := raw.OpenRaw(context.Background(), newObject)
	if err != nil { t.Fatal(err) }
	header := make([]byte, len(encryptedEvidenceMagic)+4)
	if _, err := io.ReadFull(rawFile, header); err != nil { t.Fatal(err) }
	_ = rawFile.Close()
	if got := binary.BigEndian.Uint32(header[len(encryptedEvidenceMagic):]); got != 2 {
		t.Fatalf("new evidence key version = %d, want active version 2", got)
	}
	if _, err := oldStore.Open(context.Background(), newObject); err == nil {
		t.Fatal("old-only key store must not decrypt evidence encrypted with new key")
	}
}

func TestEncryptedStoreCopiesCiphertextWithoutChangingKeyVersion(t *testing.T) {
	sourceRaw, err := NewFileStore(filepath.Join(t.TempDir(), "source"))
	if err != nil { t.Fatal(err) }
	destinationRaw, err := NewFileStore(filepath.Join(t.TempDir(), "destination"))
	if err != nil { t.Fatal(err) }
	oldKey := testEvidenceKey()
	newKey := append([]byte(nil), oldKey...)
	newKey[1] ^= 0x7a
	oldSource, err := NewEncryptedStore(sourceRaw, oldKey, 1)
	if err != nil { t.Fatal(err) }
	payload := append([]byte("%PDF-1.7\n"), []byte("ciphertext copy preserves key version")...)
	objectKey := "ef/" + string(bytes.Repeat([]byte("c"), 62))
	if _, err := oldSource.Put(context.Background(), objectKey, bytes.NewReader(payload), MaxEvidenceBytes); err != nil { t.Fatal(err) }
	sourceKeyring, err := NewEncryptedStoreWithKeyring(sourceRaw, map[uint32][]byte{1:oldKey,2:newKey}, 2)
	if err != nil { t.Fatal(err) }
	destinationKeyring, err := NewEncryptedStoreWithKeyring(destinationRaw, map[uint32][]byte{1:oldKey,2:newKey}, 2)
	if err != nil { t.Fatal(err) }
	if err := sourceKeyring.CopyEncryptedTo(context.Background(), destinationKeyring, objectKey); err != nil { t.Fatal(err) }
	reader, err := destinationKeyring.OpenVersion(context.Background(), objectKey, 1)
	if err != nil { t.Fatalf("copied object should retain key version one: %v", err) }
	actual, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || !bytes.Equal(actual, payload) { t.Fatalf("copied object did not decrypt: %v", err) }
}


func TestEncryptedStoreRejectsKeyringRollbackAndDuplicateKeys(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "invalid-keyring"))
	if err != nil { t.Fatal(err) }
	first := testEvidenceKey()
	second := append([]byte(nil), first...)
	second[0] ^= 0x44
	if _, err := NewEncryptedStoreWithKeyring(raw, map[uint32][]byte{1:first, 2:second}, 1); err == nil {
		t.Fatal("active key version lower than the highest configured version must be rejected")
	}
	if _, err := NewEncryptedStoreWithKeyring(raw, map[uint32][]byte{1:first, 2:first}, 2); err == nil {
		t.Fatal("duplicate key material across versions must be rejected")
	}
	if _, err := NewEncryptedStoreWithKeyring(raw, map[uint32][]byte{1:first}, 2); err == nil {
		t.Fatal("missing active key version must be rejected")
	}
}


func TestProcessorRejectsMismatchedQuarantineAndCleanKeyMaterial(t *testing.T) {
	quarantineRaw, err := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanRaw, err := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	quarantineKey := testEvidenceKey()
	cleanKey := append([]byte(nil), quarantineKey...)
	cleanKey[0] ^= 0x22
	quarantine, err := NewEncryptedStore(quarantineRaw, quarantineKey, 2)
	if err != nil { t.Fatal(err) }
	cleanStore, err := NewEncryptedStore(cleanRaw, cleanKey, 2)
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine:quarantine, Clean:cleanStore, Scanner:testScanner{clean:true}}
	if _, ok := processor.KeyVersion(); ok { t.Fatal("mismatched active key material must disable evidence processing") }
	if processor.HasKeyVersion(2) { t.Fatal("mismatched key material must not count as a shared key version") }
	if len(processor.KeyVersions()) != 0 { t.Fatal("mismatched stores must not expose a shared keyring version") }
}
