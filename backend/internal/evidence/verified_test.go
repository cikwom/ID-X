package evidence

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenVerifiedTempFileAuthenticatesAndChecksManifestBeforeReturning(t *testing.T) {
	store, _ := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("verified evidence"), 100)...)
	info, err := store.Put(context.Background(), "aa/"+repeatHexForTest('b', 62), bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }

	file, err := OpenVerifiedTempFile(context.Background(), store, "aa/"+repeatHexForTest('b', 62), 1, info)
	if err != nil { t.Fatalf("verified object should open: %v", err) }
	defer func() { name := file.Name(); _ = file.Close(); _ = os.Remove(name) }()
	actual, err := io.ReadAll(file)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(actual, payload) { t.Fatal("verified spool did not preserve original evidence bytes") }
}

func TestOpenVerifiedTempFileRejectsManifestMismatch(t *testing.T) {
	store, _ := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	payload := []byte("%PDF-1.7\nprivate evidence")
	info, err := store.Put(context.Background(), "aa/"+repeatHexForTest('c', 62), bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	info.Size++
	if file, err := OpenVerifiedTempFile(context.Background(), store, "aa/"+repeatHexForTest('c', 62), 1, info); err == nil {
		name := file.Name(); _ = file.Close(); _ = os.Remove(name)
		t.Fatal("manifest size mismatch must be rejected")
	}
}

func repeatHexForTest(value byte, count int) string {
	return string(bytes.Repeat([]byte{value}, count))
}


func TestOpenVerifiedTempFileRejectsManifestKeyVersionMismatch(t *testing.T) {
	store, _ := newTestEncryptedStore(t, filepath.Join(t.TempDir(), "clean"))
	payload := []byte("%PDF-1.7\nkey version binding")
	key := "aa/" + repeatHexForTest('d', 62)
	info, err := store.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil { t.Fatal(err) }
	if file, err := OpenVerifiedTempFile(context.Background(), store, key, 2, info); err == nil {
		name := file.Name()
		_ = file.Close()
		_ = os.Remove(name)
		t.Fatal("manifest key version mismatch must be rejected")
	}
}
