package evidence

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestObjectKeyIsOpaqueAndValid(t *testing.T) {
	key, err := NewObjectKey()
	if err != nil {
		t.Fatal(err)
	}
	if !validObjectKey(key) {
		t.Fatalf("generated invalid key %q", key)
	}
	for _, invalid := range []string{"../secret", "/etc/passwd", "aa/../../etc", "AA/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		if validObjectKey(invalid) {
			t.Fatalf("accepted unsafe key %q", invalid)
		}
	}
}

func TestFileStoreWritesPrivateObjectAndVerifiesMetadata(t *testing.T) {
	root := filepath.Join(t.TempDir(), "private-evidence")
	store, err := NewFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := NewObjectKey()
	payload := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("evidence"), 50)...)
	info, err := store.Put(context.Background(), key, bytes.NewReader(payload), MaxEvidenceBytes)
	if err != nil {
		t.Fatal(err)
	}
	if info.MediaType != "application/pdf" || info.Size != int64(len(payload)) {
		t.Fatalf("unexpected evidence metadata: %+v", info)
	}
	objectPath, _ := store.objectPath(key)
	fileInfo, err := os.Stat(objectPath)
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm() != 0600 {
		t.Fatalf("expected private 0600 file, got %o", fileInfo.Mode().Perm())
	}
	directoryInfo, err := os.Stat(filepath.Dir(objectPath))
	if err != nil {
		t.Fatal(err)
	}
	if directoryInfo.Mode().Perm() != 0700 {
		t.Fatalf("expected private 0700 directory, got %o", directoryInfo.Mode().Perm())
	}
	opened, err := store.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	actual := new(bytes.Buffer)
	if _, err := actual.ReadFrom(opened); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual.Bytes(), payload) {
		t.Fatal("stored evidence bytes changed")
	}
}

func TestFileStoreRejectsInvalidContentEmptyAndOversizedObjects(t *testing.T) {
	store, err := NewFileStore(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		data []byte
		limit int64
		want error
	}{
		{name: "empty", data: nil, limit: 100, want: errors.New("empty")},
		{name: "unsupported", data: []byte("not a supported evidence file"), limit: 100, want: ErrUnsupportedEvidenceType},
		{name: "oversized", data: append([]byte("%PDF-"), bytes.Repeat([]byte("x"), 20)...), limit: 10, want: ErrEvidenceTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, _ := NewObjectKey()
			_, err := store.Put(context.Background(), key, bytes.NewReader(tc.data), tc.limit)
			if err == nil {
				t.Fatal("expected evidence rejection")
			}
			if tc.name == "unsupported" && !errors.Is(err, tc.want) {
				t.Fatalf("expected unsupported type, got %v", err)
			}
			if tc.name == "oversized" && !errors.Is(err, tc.want) {
				t.Fatalf("expected size rejection, got %v", err)
			}
			path, _ := store.objectPath(key)
			if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
				t.Fatalf("failed object was not removed: %v", statErr)
			}
		})
	}
}

func TestFileStoreRejectsPathTraversalAndSymlinkRoot(t *testing.T) {
	store, err := NewFileStore(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(context.Background(), "../outside"); !errors.Is(err, ErrInvalidObjectKey) {
		t.Fatalf("expected invalid key error, got %v", err)
	}
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "evidence-link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := NewFileStore(link); err == nil {
		t.Fatal("expected symlink storage root to be rejected")
	}
}

func TestDetectMediaTypeUsesFileSignatures(t *testing.T) {
	cases := []struct{ data []byte; want string }{
		{[]byte{0xff, 0xd8, 0xff, 0x00}, "image/jpeg"},
		{[]byte("\x89PNG\r\n\x1a\nrest"), "image/png"},
		{[]byte("RIFFxxxxWEBPdata"), "image/webp"},
		{[]byte("....ftypheicdata"), "image/heic"},
		{[]byte("....ftypisomdata"), "video/mp4"},
		{[]byte("....ftypM4A data"), ""},
		{[]byte("....ftypmif1data"), ""},
		{[]byte("\x1a\x45\xdf\xa3data"), "video/webm"},
		{[]byte("%PDF-1.7"), "application/pdf"},
	}
	for _, tc := range cases {
		if got := DetectMediaType(tc.data); got != tc.want {
			t.Errorf("DetectMediaType(%q) = %q, want %q", tc.data, got, tc.want)
		}
	}
}
