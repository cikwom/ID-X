package evidence

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRescanPendingPromotesAndRecoversIdempotently(t *testing.T) {
	quarantine, quarantineRaw := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	cleanStore, cleanRaw := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	key, err := NewObjectKey()
	if err != nil { t.Fatal(err) }
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("pending evidence"), 50)...)
	expected, err := quarantine.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: true}}

	status, err := processor.RescanPending(context.Background(), key, expected)
	if err != nil || status != ScanClean {
		t.Fatalf("expected clean promotion, got status=%s err=%v", status, err)
	}
	if _, err := quarantineRaw.OpenRaw(context.Background(), key); !os.IsNotExist(err) {
		t.Fatalf("quarantine copy should be removed after promotion: %v", err)
	}
	opened, err := cleanStore.Open(context.Background(), key)
	if err != nil { t.Fatal(err) }
	actual, err := io.ReadAll(opened)
	_ = opened.Close()
	if err != nil || !bytes.Equal(actual, payload) {
		t.Fatalf("promoted evidence failed decryption: %v", err)
	}
	raw, err := cleanRaw.OpenRaw(context.Background(), key)
	if err != nil { t.Fatal(err) }
	ciphertext, err := io.ReadAll(raw)
	_ = raw.Close()
	if err != nil { t.Fatal(err) }
	if bytes.Contains(ciphertext, []byte("pending evidence")) { t.Fatal("promoted evidence is not encrypted at rest") }

	// Simulate a worker retry after the object move succeeded but the DB commit
	// failed. The clean copy is verified and the already-removed quarantine copy
	// is treated as an idempotent completion.
	status, err = processor.RescanPending(context.Background(), key, expected)
	if err != nil || status != ScanClean {
		t.Fatalf("expected idempotent clean recovery, got status=%s err=%v", status, err)
	}
}

func TestRescanPendingRejectsInfectedAndKeepsItQuarantined(t *testing.T) {
	quarantine, quarantineRaw := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	cleanStore, _ := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	key, _ := NewObjectKey()
	payload := append([]byte("%PDF-1.7\n"), []byte("infected evidence")...)
	expected, err := quarantine.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: false}}
	status, err := processor.RescanPending(context.Background(), key, expected)
	if err != nil || status != ScanRejected {
		t.Fatalf("expected rejected status, got status=%s err=%v", status, err)
	}
	if _, err := quarantineRaw.OpenRaw(context.Background(), key); err != nil {
		t.Fatalf("rejected evidence must remain in quarantine: %v", err)
	}
	if _, err := cleanStore.Open(context.Background(), key); !os.IsNotExist(err) {
		t.Fatalf("infected evidence must not enter clean storage: %v", err)
	}
}

func TestRescanPendingLeavesScannerFailuresPending(t *testing.T) {
	quarantine, quarantineRaw := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	cleanStore, _ := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	key, _ := NewObjectKey()
	payload := append([]byte("%PDF-1.7\n"), []byte("retry after scanner outage")...)
	expected, err := quarantine.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{err: os.ErrDeadlineExceeded}}
	status, err := processor.RescanPending(context.Background(), key, expected)
	if err == nil || status != ScanPending {
		t.Fatalf("scanner failure must leave evidence pending: status=%s err=%v", status, err)
	}
	if _, err := quarantineRaw.OpenRaw(context.Background(), key); err != nil {
		t.Fatalf("pending evidence must remain quarantined: %v", err)
	}
}
