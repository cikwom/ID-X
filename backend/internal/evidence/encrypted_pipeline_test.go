package evidence

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestProcessorEncryptsQuarantineAndCleanEvidenceAtRest(t *testing.T) {
	quarantineRaw, err := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanRaw, err := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	quarantine, err := NewEncryptedStore(quarantineRaw, testEvidenceKey(), 2)
	if err != nil { t.Fatal(err) }
	cleanStore, err := NewEncryptedStore(cleanRaw, testEvidenceKey(), 2)
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: true}}
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("private evidence"), 100)...)
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err != nil { t.Fatal(err) }
	if result.Status != ScanClean { t.Fatalf("expected clean result, got %+v", result) }

	rawFile, err := cleanRaw.OpenRaw(context.Background(), result.ObjectKey)
	if err != nil { t.Fatal(err) }
	ciphertext, err := io.ReadAll(rawFile)
	_ = rawFile.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(ciphertext, []byte("private evidence")) || bytes.HasPrefix(ciphertext, []byte("%PDF-")) {
		t.Fatal("clean evidence was not encrypted at rest")
	}
	opened, err := cleanStore.Open(context.Background(), result.ObjectKey)
	if err != nil { t.Fatal(err) }
	plaintext, err := io.ReadAll(opened)
	_ = opened.Close()
	if err != nil || !bytes.Equal(plaintext, payload) {
		t.Fatalf("clean evidence could not be decrypted: %v", err)
	}
	if _, err := quarantineRaw.OpenRaw(context.Background(), result.ObjectKey); !os.IsNotExist(err) {
		t.Fatalf("quarantine copy should be removed after clean promotion: %v", err)
	}
}

func TestProcessorKeepsScannerFailureEncryptedInQuarantine(t *testing.T) {
	quarantineRaw, err := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanRaw, err := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	quarantine, _ := NewEncryptedStore(quarantineRaw, testEvidenceKey(), 2)
	cleanStore, _ := NewEncryptedStore(cleanRaw, testEvidenceKey(), 2)
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{err: errors.New("scanner unavailable")}}
	payload := append([]byte("%PDF-1.7\n"), []byte("pending evidence")...)
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err == nil || result.Status != ScanPending { t.Fatalf("expected pending result after scanner failure: %+v %v", result, err) }
	rawFile, err := quarantineRaw.OpenRaw(context.Background(), result.ObjectKey)
	if err != nil { t.Fatal(err) }
	ciphertext, err := io.ReadAll(rawFile)
	_ = rawFile.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(ciphertext, []byte("pending evidence")) || bytes.HasPrefix(ciphertext, []byte("%PDF-")) {
		t.Fatal("quarantined evidence was not encrypted at rest")
	}
	opened, err := quarantine.Open(context.Background(), result.ObjectKey)
	if err != nil { t.Fatal(err) }
	plaintext, err := io.ReadAll(opened)
	_ = opened.Close()
	if err != nil || !bytes.Equal(plaintext, payload) { t.Fatalf("pending quarantine evidence could not be decrypted: %v", err) }
}

func TestProcessorRejectsEncryptedStoresSharingOneRoot(t *testing.T) {
	raw, err := NewFileStore(filepath.Join(t.TempDir(), "shared"))
	if err != nil { t.Fatal(err) }
	quarantine, _ := NewEncryptedStore(raw, testEvidenceKey(), 1)
	cleanStore, _ := NewEncryptedStore(raw, testEvidenceKey(), 1)
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: true}}
	if _, err := processor.Ingest(context.Background(), bytes.NewReader([]byte("%PDF-1.7"))); err == nil {
		t.Fatal("encrypted quarantine and clean stores must use separate roots")
	}
}
