package evidence

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	MaxEvidenceBytes int64 = 100 << 20
	EvidenceChunkSize int64 = 64 << 10
	maxEvidenceChunks int64 = (MaxEvidenceBytes + EvidenceChunkSize - 1) / EvidenceChunkSize
	MaxStoredEvidenceBytes int64 = MaxEvidenceBytes + maxEvidenceChunks*(4+12+16) + 92
)

var ErrInvalidObjectKey = errors.New("invalid evidence object key")
var ErrEvidenceTooLarge = errors.New("evidence exceeds maximum size")
var ErrEmptyEvidence = errors.New("evidence file is empty")
var ErrUnsupportedEvidenceType = errors.New("unsupported evidence content type")

type ObjectInfo struct {
	Size      int64
	SHA256    [32]byte
	MediaType string
}

type ObjectStore interface {
	Put(context.Context, string, io.Reader, int64) (ObjectInfo, error)
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type RawObjectStore interface {
	PutRaw(context.Context, string, io.Reader, int64) (int64, error)
	OpenRaw(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type FileStore struct {
	root string
}

func NewFileStore(root string) (*FileStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("evidence storage root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve evidence storage root: %w", err)
	}
	if absolute == string(filepath.Separator) {
		return nil, errors.New("evidence storage root cannot be filesystem root")
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return nil, fmt.Errorf("create evidence storage root: %w", err)
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, fmt.Errorf("inspect evidence storage root: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("evidence storage root must be a real directory, not a symlink")
	}
	if err := os.Chmod(absolute, 0700); err != nil {
		return nil, fmt.Errorf("secure evidence storage root permissions: %w", err)
	}
	return &FileStore{root: absolute}, nil
}

func NewObjectKey() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate evidence object key: %w", err)
	}
	encoded := hex.EncodeToString(random)
	return encoded[:2] + "/" + encoded[2:], nil
}

func validObjectKey(key string) bool {
	if len(key) != 65 || key[2] != '/' {
		return false
	}
	for i, r := range key {
		if i == 2 {
			continue
		}
		if !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func (s *FileStore) objectPath(key string) (string, error) {
	if !validObjectKey(key) {
		return "", ErrInvalidObjectKey
	}
	return filepath.Join(s.root, key[:2], key[3:]), nil
}

func (s *FileStore) Put(ctx context.Context, key string, source io.Reader, limit int64) (ObjectInfo, error) {
	return s.put(ctx, key, source, limit, true)
}

func (s *FileStore) PutRaw(ctx context.Context, key string, source io.Reader, limit int64) (int64, error) {
	info, err := s.put(ctx, key, source, limit, false)
	return info.Size, err
}

func (s *FileStore) put(ctx context.Context, key string, source io.Reader, limit int64, validateContent bool) (ObjectInfo, error) {
	var result ObjectInfo
	maximum := MaxStoredEvidenceBytes
	if validateContent {
		maximum = MaxEvidenceBytes
	}
	if limit <= 0 || limit > maximum {
		limit = maximum
	}
	path, err := s.objectPath(key)
	if err != nil {
		return result, err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return result, fmt.Errorf("create private evidence directory: %w", err)
	}
	dirInfo, err := os.Lstat(directory)
	if err != nil || !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 {
		return result, errors.New("private evidence shard is not a real directory")
	}
	if err := os.Chmod(directory, 0700); err != nil {
		return result, fmt.Errorf("secure evidence shard permissions: %w", err)
	}

	file, err := os.CreateTemp(directory, ".evidence-*")
	if err != nil {
		return result, fmt.Errorf("create private evidence staging object: %w", err)
	}
	temporaryPath := file.Name()
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		_ = os.Remove(temporaryPath)
		return result, fmt.Errorf("secure private evidence staging permissions: %w", err)
	}
	committed := false
	defer func() {
		_ = file.Close()
		if !committed {
			_ = os.Remove(temporaryPath)
		}
	}()

	hash := sha256.New()
	var prefix []byte
	buffer := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		n, readErr := source.Read(buffer)
		if n > 0 {
			if result.Size+int64(n) > limit {
				return result, ErrEvidenceTooLarge
			}
			if validateContent && len(prefix) < 512 {
				remaining := 512 - len(prefix)
				if n < remaining {
					remaining = n
				}
				prefix = append(prefix, buffer[:remaining]...)
			}
			if _, err := hash.Write(buffer[:n]); err != nil {
				return result, err
			}
			if _, err := file.Write(buffer[:n]); err != nil {
				return result, fmt.Errorf("write private evidence object: %w", err)
			}
			result.Size += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return result, fmt.Errorf("read evidence input: %w", readErr)
		}
		if n == 0 {
			return result, io.ErrNoProgress
		}
	}
	if result.Size == 0 {
		return result, ErrEmptyEvidence
	}
	if validateContent {
		result.MediaType = DetectMediaType(prefix)
		if result.MediaType == "" {
			return result, ErrUnsupportedEvidenceType
		}
	}
	if err := file.Sync(); err != nil {
		return result, fmt.Errorf("sync private evidence object: %w", err)
	}
	if err := file.Close(); err != nil {
		return result, fmt.Errorf("close private evidence staging object: %w", err)
	}
	if err := os.Link(temporaryPath, path); err != nil {
		return result, fmt.Errorf("publish private evidence object without overwrite: %w", err)
	}
	if err := os.Remove(temporaryPath); err != nil {
		_ = os.Remove(path)
		return result, fmt.Errorf("remove private evidence staging object: %w", err)
	}
	copy(result.SHA256[:], hash.Sum(nil))
	committed = true
	return result, nil
}

func (s *FileStore) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.objectPath(key)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("evidence object is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, errors.New("evidence object changed during open")
	}
	return file, nil
}

func (s *FileStore) OpenRaw(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.Open(ctx, key)
}

func (s *FileStore) storageRoot() string { return s.root }

func DetectMediaType(prefix []byte) string {
	switch {
	case len(prefix) >= 3 && prefix[0] == 0xff && prefix[1] == 0xd8 && prefix[2] == 0xff:
		return "image/jpeg"
	case len(prefix) >= 8 && string(prefix[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(prefix) >= 12 && string(prefix[:4]) == "RIFF" && string(prefix[8:12]) == "WEBP":
		return "image/webp"
	case len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" &&
		isHEICBrand(string(prefix[8:12])):
		return "image/heic"
	case len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" &&
		isMP4VideoBrand(string(prefix[8:12])):
		return "video/mp4"
	case len(prefix) >= 4 && string(prefix[:4]) == "\x1a\x45\xdf\xa3":
		return "video/webm"
	case len(prefix) >= 5 && string(prefix[:5]) == "%PDF-":
		return "application/pdf"
	default:
		return ""
	}
}


func (s *FileStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.objectPath(key)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("evidence object is not a regular file")
	}
	return os.Remove(path)
}


func isHEICBrand(brand string) bool {
	switch brand {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
		return true
	default:
		return false
	}
}

func isMP4VideoBrand(brand string) bool {
	switch brand {
	case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "mp41", "mp42",
		"avc1", "M4V ", "dash", "MSNV", "3gp4", "3gp5", "3gp6":
		return true
	default:
		return false
	}
}
