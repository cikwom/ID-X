package evidence

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestS3RawStoreStoresAndRetrievesEncryptedObject(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=test-access/") {
			http.Error(w, "missing SigV4 authorization", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil { http.Error(w, "read body", http.StatusBadRequest); return }
			mu.Lock()
			objects[r.URL.Path] = data
			mu.Unlock()
			if checksum := r.Header.Get("x-amz-checksum-crc32"); checksum != "" {
				w.Header().Set("x-amz-checksum-crc32", checksum)
			}
			w.Header().Set("ETag", "\"test-etag\"")
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			mu.Lock()
			data, ok := objects[r.URL.Path]
			mu.Unlock()
			if !ok { http.NotFound(w, r); return }
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(data)
		case http.MethodDelete:
			mu.Lock()
			delete(objects, r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unsupported", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	store, err := NewS3RawStore(context.Background(), server.URL, "us-east-1", "id-x-quarantine", "quarantine", "test-access", "test-secret")
	if err != nil { t.Fatalf("create S3 store: %v", err) }
	key := "ab/" + strings.Repeat("c", 62)
	payload := []byte("IDXEVID1 encrypted bytes only")
	written, err := store.PutRaw(context.Background(), key, bytes.NewReader(payload), MaxStoredEvidenceBytes)
	if err != nil { t.Fatalf("put encrypted object: %v", err) }
	if written != int64(len(payload)) { t.Fatalf("stored size = %d, want %d", written, len(payload)) }

	reader, err := store.OpenRaw(context.Background(), key)
	if err != nil { t.Fatalf("open encrypted object: %v", err) }
	actual, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil { t.Fatalf("read/close object: read=%v close=%v", err, closeErr) }
	if !bytes.Equal(actual, payload) { t.Fatal("S3 object contents changed") }

	if err := store.Delete(context.Background(), key); err != nil { t.Fatalf("delete encrypted object: %v", err) }
	if _, err := store.OpenRaw(context.Background(), key); err == nil { t.Fatal("deleted object must not be retrievable") }
}

func TestS3RawStoreRejectsUnsafeKeysAndInvalidEndpoints(t *testing.T) {
	for _, endpoint := range []string{"", "http://example.com", "https://user:pass@example.com", "https://example.com/path", "file:///tmp/bucket"} {
		if _, err := NewS3RawStore(context.Background(), endpoint, "us-east-1", "id-x-clean", "clean", "key", "secret"); err == nil {
			t.Errorf("endpoint %q should be rejected", endpoint)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	store, err := NewS3RawStore(context.Background(), server.URL, "us-east-1", "id-x-clean", "clean", "key", "secret")
	if err != nil { t.Fatal(err) }
	if _, err := store.OpenRaw(context.Background(), "../private"); err == nil {
		t.Fatal("unsafe object key must be rejected")
	}
}

func TestS3RawStoreEnforcesEncryptedObjectSizeLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	store, err := NewS3RawStore(context.Background(), server.URL, "us-east-1", "id-x-clean", "clean", "key", "secret")
	if err != nil { t.Fatal(err) }
	key := "ab/" + strings.Repeat("d", 62)
	if _, err := store.PutRaw(context.Background(), key, strings.NewReader("12345"), 4); err != ErrEvidenceTooLarge {
		t.Fatalf("expected size limit rejection, got %v", err)
	}
}
