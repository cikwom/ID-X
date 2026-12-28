package evidence

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
)

// OpenVerifiedTempFile authenticates the complete encrypted stream and checks
// its manifest metadata before returning a seekable plaintext file. Callers
// must close the file and remove file.Name() after use.
func OpenVerifiedTempFile(ctx context.Context, store ObjectStore, objectKey string, expectedKeyVersion uint32, expected ObjectInfo) (*os.File, error) {
	if store == nil {
		return nil, errors.New("clean evidence store is unavailable")
	}
	encryptedStore, ok := store.(*EncryptedStore)
	if !ok || expectedKeyVersion == 0 {
		return nil, errors.New("versioned encrypted evidence storage is required")
	}
	reader, err := encryptedStore.OpenVersion(ctx, objectKey, expectedKeyVersion)
	if err != nil {
		return nil, fmt.Errorf("open encrypted evidence: %w", err)
	}
	readerClosed := false
	defer func() { if !readerClosed { _ = reader.Close() } }()

	file, err := os.CreateTemp("", "id-x-evidence-verified-*")
	if err != nil {
		return nil, fmt.Errorf("create private evidence verification spool: %w", err)
	}
	tempReady := false
	defer func() {
		if !tempReady {
			name := file.Name()
			_ = file.Close()
			_ = os.Remove(name)
		}
	}()
	if err := file.Chmod(0600); err != nil {
		return nil, fmt.Errorf("secure evidence verification spool: %w", err)
	}

	hash := sha256.New()
	prefix := make([]byte, 512)
	n, readErr := io.ReadFull(reader, prefix)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("read evidence prefix: %w", readErr)
	}
	prefix = prefix[:n]
	if n > 0 {
		if _, err := file.Write(prefix); err != nil {
			return nil, fmt.Errorf("write evidence verification spool: %w", err)
		}
		_, _ = hash.Write(prefix)
	}
	remaining, err := io.Copy(io.MultiWriter(file, hash), reader)
	if err != nil {
		return nil, fmt.Errorf("authenticate complete evidence stream: %w", err)
	}
	if err := reader.Close(); err != nil {
		readerClosed = true
		return nil, fmt.Errorf("close authenticated evidence stream: %w", err)
	}
	readerClosed = true
	size := int64(n) + remaining
	if size != expected.Size || size <= 0 {
		return nil, errors.New("evidence size does not match its manifest")
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	if digest != expected.SHA256 {
		return nil, errors.New("evidence digest does not match its manifest")
	}
	if DetectMediaType(prefix) != expected.MediaType {
		return nil, errors.New("evidence media type does not match its manifest")
	}
	if err := file.Sync(); err != nil {
		return nil, fmt.Errorf("sync evidence verification spool: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind evidence verification spool: %w", err)
	}
	tempReady = true
	return file, nil
}
