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

func TestRetryQuarantinedPromotesPendingEvidenceAfterScannerRecovers(t *testing.T) {
	quarantine, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanStore, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	processor := Processor{
		Quarantine: quarantine,
		Clean: cleanStore,
		Scanner: testScanner{err: errors.New("scanner unavailable")},
	}
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("private evidence"), 40)...)
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err == nil || result.Status != ScanPending {
		t.Fatalf("expected pending quarantine after scanner outage, result=%+v err=%v", result, err)
	}

	processor.Scanner = testScanner{clean: true}
	status, err := processor.RetryQuarantined(context.Background(), result.ObjectKey, result.Info)
	if err != nil || status != ScanClean {
		t.Fatalf("expected retry to promote clean evidence, status=%q err=%v", status, err)
	}
	if _, err := quarantine.Open(context.Background(), result.ObjectKey); !os.IsNotExist(err) {
		t.Fatalf("quarantine copy should be removed after successful retry: %v", err)
	}
	opened, err := cleanStore.Open(context.Background(), result.ObjectKey)
	if err != nil { t.Fatalf("clean evidence was not promoted: %v", err) }
	restored, err := io.ReadAll(opened)
	_ = opened.Close()
	if err != nil || !bytes.Equal(restored, payload) {
		t.Fatalf("promoted evidence did not preserve original bytes: %v", err)
	}
}

func TestRetryQuarantinedReconcilesCleanCopyAfterManifestCommitFailure(t *testing.T) {
	quarantine, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanStore, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: true}}
	payload := append([]byte("%PDF-1.7\n"), []byte("already promoted")...)
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err != nil || result.Status != ScanClean {
		t.Fatalf("expected initial clean promotion, result=%+v err=%v", result, err)
	}

	status, err := processor.RetryQuarantined(context.Background(), result.ObjectKey, result.Info)
	if err != nil || status != ScanClean {
		t.Fatalf("expected retry reconciliation to verify existing clean object, status=%q err=%v", status, err)
	}
}

func TestRetryQuarantinedRejectsManifestIntegrityMismatch(t *testing.T) {
	quarantine, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanStore, err := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{err: errors.New("scanner unavailable")}}
	payload := []byte("%PDF-1.7\npending")
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err == nil || result.Status != ScanPending { t.Fatalf("expected pending result, got %+v %v", result, err) }
	processor.Scanner = testScanner{clean: true}
	wrong := result.Info
	wrong.Size++
	status, err := processor.RetryQuarantined(context.Background(), result.ObjectKey, wrong)
	if err == nil || status != ScanPending {
		t.Fatalf("manifest mismatch must not be promoted, status=%q err=%v", status, err)
	}
}
