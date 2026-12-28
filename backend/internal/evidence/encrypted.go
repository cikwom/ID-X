package evidence

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
)

var encryptedEvidenceMagic = []byte("IDXEVID1")

const encryptedFooterMarker uint32 = ^uint32(0)

type EncryptedStore struct {
	store   RawObjectStore
	key     []byte
	version uint32
}

func NewEncryptedStore(store RawObjectStore, key []byte, version uint32) (*EncryptedStore, error) {
	if store == nil {
		return nil, errors.New("encrypted evidence backing store is required")
	}
	if len(key) != 32 {
		return nil, errors.New("evidence encryption key must be exactly 32 bytes")
	}
	if version == 0 {
		return nil, errors.New("evidence encryption key version must be positive")
	}
	return &EncryptedStore{store: store, key: append([]byte(nil), key...), version: version}, nil
}

func (s *EncryptedStore) KeyVersion() uint32 { return s.version }

func (s *EncryptedStore) Put(ctx context.Context, objectKey string, source io.Reader, limit int64) (ObjectInfo, error) {
	var empty ObjectInfo
	if limit <= 0 || limit > MaxEvidenceBytes {
		limit = MaxEvidenceBytes
	}
	reader, writer := io.Pipe()
	type encryptionResult struct {
		info ObjectInfo
		err  error
	}
	resultChannel := make(chan encryptionResult, 1)
	go func() {
		info, err := encryptEvidence(ctx, writer, objectKey, source, s.key, s.version, limit)
		if err != nil {
			_ = writer.CloseWithError(err)
		} else {
			_ = writer.Close()
		}
		resultChannel <- encryptionResult{info: info, err: err}
	}()

	_, storeErr := s.store.PutRaw(ctx, objectKey, reader, MaxStoredEvidenceBytes)
	_ = reader.Close()
	encrypted := <-resultChannel
	if storeErr != nil {
		_ = s.store.Delete(context.Background(), objectKey)
		if encrypted.err != nil {
			return empty, fmt.Errorf("encrypt evidence: %w", encrypted.err)
		}
		return empty, fmt.Errorf("store encrypted evidence: %w", storeErr)
	}
	if encrypted.err != nil {
		_ = s.store.Delete(context.Background(), objectKey)
		return empty, fmt.Errorf("encrypt evidence: %w", encrypted.err)
	}
	return encrypted.info, nil
}

func (s *EncryptedStore) Open(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source, err := s.store.OpenRaw(ctx, objectKey)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		_ = source.Close()
		return nil, fmt.Errorf("create evidence decryption cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		_ = source.Close()
		return nil, fmt.Errorf("create evidence decryption authenticator: %w", err)
	}
	return &encryptedEvidenceReader{
		source: source,
		reader: bufio.NewReader(source),
		aead: aead,
		objectKey: objectKey,
		version: s.version,
		hash: sha256.New(),
	}, nil
}

func (s *EncryptedStore) Delete(ctx context.Context, objectKey string) error {
	return s.store.Delete(ctx, objectKey)
}

func (s *EncryptedStore) storageRoot() string {
	if rooted, ok := s.store.(interface{ storageRoot() string }); ok {
		return rooted.storageRoot()
	}
	return ""
}

func encryptEvidence(ctx context.Context, destination io.Writer, objectKey string, source io.Reader, key []byte, version uint32, limit int64) (ObjectInfo, error) {
	var info ObjectInfo
	block, err := aes.NewCipher(key)
	if err != nil {
		return info, fmt.Errorf("create evidence encryption cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return info, fmt.Errorf("create evidence encryption authenticator: %w", err)
	}
	header := make([]byte, len(encryptedEvidenceMagic)+4)
	copy(header, encryptedEvidenceMagic)
	binary.BigEndian.PutUint32(header[len(encryptedEvidenceMagic):], version)
	if err := writeAll(destination, header); err != nil {
		return info, fmt.Errorf("write encrypted evidence header: %w", err)
	}

	hash := sha256.New()
	prefix := make([]byte, 0, 512)
	buffer := make([]byte, EvidenceChunkSize)
	var chunkIndex uint64
	for {
		if err := ctx.Err(); err != nil {
			return info, err
		}
		n, readErr := io.ReadFull(source, buffer)
		if n > 0 {
			if info.Size+int64(n) > limit {
				return info, ErrEvidenceTooLarge
			}
			if len(prefix) < 512 {
				remaining := 512 - len(prefix)
				if n < remaining {
					remaining = n
				}
				prefix = append(prefix, buffer[:remaining]...)
			}
			if _, err := hash.Write(buffer[:n]); err != nil {
				return info, err
			}
			nonce := make([]byte, aead.NonceSize())
			if _, err := rand.Read(nonce); err != nil {
				return info, fmt.Errorf("generate evidence chunk nonce: %w", err)
			}
			ciphertext := aead.Seal(nil, nonce, buffer[:n], evidenceAAD(objectKey, version, chunkIndex))
			var length [4]byte
			binary.BigEndian.PutUint32(length[:], uint32(len(ciphertext)))
			if err := writeAll(destination, length[:]); err != nil {
				return info, fmt.Errorf("write evidence chunk length: %w", err)
			}
			if err := writeAll(destination, nonce); err != nil {
				return info, fmt.Errorf("write evidence chunk nonce: %w", err)
			}
			if err := writeAll(destination, ciphertext); err != nil {
				return info, fmt.Errorf("write encrypted evidence chunk: %w", err)
			}
			info.Size += int64(n)
			chunkIndex++
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return info, fmt.Errorf("read evidence for encryption: %w", readErr)
		}
	}
	if info.Size == 0 {
		return info, errors.New("evidence file is empty")
	}
	info.MediaType = DetectMediaType(prefix)
	if info.MediaType == "" {
		return info, ErrUnsupportedEvidenceType
	}
	copy(info.SHA256[:], hash.Sum(nil))
	summary := make([]byte, 16+sha256.Size)
	binary.BigEndian.PutUint64(summary[:8], uint64(info.Size))
	binary.BigEndian.PutUint64(summary[8:16], chunkIndex)
	copy(summary[16:], info.SHA256[:])
	footerNonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(footerNonce); err != nil {
		return info, fmt.Errorf("generate evidence footer nonce: %w", err)
	}
	footer := aead.Seal(nil, footerNonce, summary, evidenceAAD(objectKey, version, ^uint64(0)))
	var footerMarker [4]byte
	binary.BigEndian.PutUint32(footerMarker[:], encryptedFooterMarker)
	if err := writeAll(destination, footerMarker[:]); err != nil {
		return info, fmt.Errorf("write encrypted evidence footer marker: %w", err)
	}
	if err := writeAll(destination, footerNonce); err != nil {
		return info, fmt.Errorf("write encrypted evidence footer nonce: %w", err)
	}
	if err := writeAll(destination, footer); err != nil {
		return info, fmt.Errorf("write encrypted evidence footer: %w", err)
	}
	return info, nil
}

func evidenceAAD(objectKey string, version uint32, chunkIndex uint64) []byte {
	return []byte(fmt.Sprintf("id-x-evidence:%d:%s:%d", version, objectKey, chunkIndex))
}

type encryptedEvidenceReader struct {
	source     io.ReadCloser
	reader     *bufio.Reader
	aead       cipher.AEAD
	objectKey  string
	version    uint32
	chunkIndex uint64
	totalSize  int64
	hash       hash.Hash
	current    []byte
	done       bool
	terminalErr error
	headerRead bool
}

func (r *encryptedEvidenceReader) Read(destination []byte) (int, error) {
	if len(destination) == 0 {
		return 0, nil
	}
	for len(r.current) == 0 && !r.done {
		if err := r.loadChunk(); err != nil {
			r.done = true
			r.terminalErr = err
			return 0, err
		}
	}
	if len(r.current) == 0 {
		if r.terminalErr != nil {
			return 0, r.terminalErr
		}
		return 0, io.EOF
	}
	n := copy(destination, r.current)
	r.current = r.current[n:]
	return n, nil
}

func (r *encryptedEvidenceReader) loadChunk() error {
	if !r.headerRead {
		header := make([]byte, len(encryptedEvidenceMagic)+4)
		if _, err := io.ReadFull(r.reader, header); err != nil {
			return fmt.Errorf("read encrypted evidence header: %w", err)
		}
		if string(header[:len(encryptedEvidenceMagic)]) != string(encryptedEvidenceMagic) {
			return errors.New("invalid encrypted evidence format")
		}
		if binary.BigEndian.Uint32(header[len(encryptedEvidenceMagic):]) != r.version {
			return errors.New("evidence encryption key version mismatch")
		}
		r.headerRead = true
	}

	var lengthBytes [4]byte
	if _, err := io.ReadFull(r.reader, lengthBytes[:]); err != nil {
		return fmt.Errorf("read encrypted evidence chunk length: %w", err)
	}
	length := binary.BigEndian.Uint32(lengthBytes[:])
	if length == encryptedFooterMarker {
		return r.verifyFooter()
	}
	if length == 0 || length < uint32(r.aead.Overhead()) || length > uint32(EvidenceChunkSize)+uint32(r.aead.Overhead()) {
		return errors.New("invalid encrypted evidence chunk size")
	}
	nonce := make([]byte, r.aead.NonceSize())
	if _, err := io.ReadFull(r.reader, nonce); err != nil {
		return fmt.Errorf("read encrypted evidence nonce: %w", err)
	}
	ciphertext := make([]byte, int(length))
	if _, err := io.ReadFull(r.reader, ciphertext); err != nil {
		return fmt.Errorf("read encrypted evidence chunk: %w", err)
	}
	plaintext, err := r.aead.Open(nil, nonce, ciphertext, evidenceAAD(r.objectKey, r.version, r.chunkIndex))
	if err != nil {
		return errors.New("encrypted evidence authentication failed")
	}
	if len(plaintext) == 0 {
		return errors.New("encrypted evidence contains an empty chunk")
	}
	if r.totalSize+int64(len(plaintext)) > MaxEvidenceBytes {
		return ErrEvidenceTooLarge
	}
	_, _ = r.hash.Write(plaintext)
	r.totalSize += int64(len(plaintext))
	r.chunkIndex++
	r.current = plaintext
	return nil
}

func (r *encryptedEvidenceReader) Close() error {
	return r.source.Close()
}


func (r *encryptedEvidenceReader) verifyFooter() error {
	nonce := make([]byte, r.aead.NonceSize())
	if _, err := io.ReadFull(r.reader, nonce); err != nil {
		return fmt.Errorf("read encrypted evidence footer nonce: %w", err)
	}
	ciphertext := make([]byte, 16+sha256.Size+r.aead.Overhead())
	if _, err := io.ReadFull(r.reader, ciphertext); err != nil {
		return fmt.Errorf("read encrypted evidence footer: %w", err)
	}
	summary, err := r.aead.Open(nil, nonce, ciphertext, evidenceAAD(r.objectKey, r.version, ^uint64(0)))
	if err != nil {
		return errors.New("encrypted evidence footer authentication failed")
	}
	expectedSize := binary.BigEndian.Uint64(summary[:8])
	expectedChunks := binary.BigEndian.Uint64(summary[8:16])
	if expectedSize != uint64(r.totalSize) || expectedChunks != r.chunkIndex || !bytes.Equal(summary[16:], r.hash.Sum(nil)) {
		return errors.New("encrypted evidence stream integrity check failed")
	}
	if _, err := r.reader.ReadByte(); err == nil {
		return errors.New("unexpected trailing bytes after encrypted evidence footer")
	} else if err != io.EOF {
		return fmt.Errorf("verify encrypted evidence footer: %w", err)
	}
	r.done = true
	return nil
}

func (s *EncryptedStore) encryptedEvidenceStore() {}
