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

type testScanner struct {
	clean bool
	err error
}

func (s testScanner) Scan(_ context.Context, source io.Reader) (bool, error) {
	_, err := io.Copy(io.Discard, source)
	if err != nil { return false, err }
	return s.clean, s.err
}

func TestProcessorPromotesOnlyCleanEvidenceAndVerifiesIntegrity(t *testing.T) {
	quarantine, err := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	if err != nil { t.Fatal(err) }
	cleanStore, err := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	if err != nil { t.Fatal(err) }
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: true}}
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("private evidence"), 20)...)
	result, err := processor.Ingest(context.Background(), bytes.NewReader(payload))
	if err != nil { t.Fatal(err) }
	if result.Status != ScanClean || result.ObjectKey == "" || result.Info.MediaType != "application/pdf" {
		t.Fatalf("unexpected clean result: %+v", result)
	}
	if _, err := cleanStore.Open(context.Background(), result.ObjectKey); err != nil {
		t.Fatalf("clean object was not promoted: %v", err)
	}
	if _, err := quarantine.Open(context.Background(), result.ObjectKey); !os.IsNotExist(err) {
		t.Fatalf("clean object must not remain in quarantine: %v", err)
	}
}

func TestProcessorKeepsInfectedEvidenceInQuarantine(t *testing.T) {
	quarantine, _ := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	cleanStore, _ := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{clean: false}}
	result, err := processor.Ingest(context.Background(), bytes.NewReader([]byte("%PDF-1.7 infected")))
	if err != nil { t.Fatal(err) }
	if result.Status != ScanRejected { t.Fatalf("expected rejected status, got %+v", result) }
	if _, err := quarantine.Open(context.Background(), result.ObjectKey); err != nil {
		t.Fatalf("rejected evidence should remain quarantined for controlled review: %v", err)
	}
	if _, err := cleanStore.Open(context.Background(), result.ObjectKey); !os.IsNotExist(err) {
		t.Fatalf("infected evidence was promoted to clean storage: %v", err)
	}
}

func TestProcessorFailsClosedAndLeavesPendingEvidenceWhenScannerUnavailable(t *testing.T) {
	quarantine, _ := NewFileStore(filepath.Join(t.TempDir(), "quarantine"))
	cleanStore, _ := NewFileStore(filepath.Join(t.TempDir(), "clean"))
	scanFailure := errors.New("scanner unavailable")
	processor := Processor{Quarantine: quarantine, Clean: cleanStore, Scanner: testScanner{err: scanFailure}}
	result, err := processor.Ingest(context.Background(), bytes.NewReader([]byte("%PDF-1.7 pending")))
	if err == nil || result.Status != ScanPending {
		t.Fatalf("scanner failure must leave pending evidence, result=%+v err=%v", result, err)
	}
	if _, err := quarantine.Open(context.Background(), result.ObjectKey); err != nil {
		t.Fatalf("pending evidence must remain quarantined: %v", err)
	}
	if _, err := cleanStore.Open(context.Background(), result.ObjectKey); !os.IsNotExist(err) {
		t.Fatalf("pending evidence must not appear in clean storage: %v", err)
	}
}

func TestProcessorRejectsMissingScannerAndSharedStorageRoots(t *testing.T) {
	quarantine, _ := NewFileStore(filepath.Join(t.TempDir(), "same"))
	if _, err := (Processor{Quarantine: quarantine, Clean: quarantine, Scanner: testScanner{clean: true}}).Ingest(context.Background(), bytes.NewReader([]byte("%PDF-1.7"))); err == nil {
		t.Fatal("quarantine and clean stores must be separate")
	}
	other, _ := NewFileStore(filepath.Join(t.TempDir(), "other"))
	if _, err := (Processor{Quarantine: quarantine, Clean: other}).Ingest(context.Background(), bytes.NewReader([]byte("%PDF-1.7"))); err == nil {
		t.Fatal("missing scanner must fail closed")
	}
}
