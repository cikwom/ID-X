package evidence

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
)

func (p Processor) RescanPending(ctx context.Context, objectKey string, expected ObjectInfo) (ScanStatus, error) {
	if p.Quarantine == nil || p.Clean == nil || p.Scanner == nil {
		return ScanPending, errors.New("evidence quarantine, clean storage, and malware scanner are required")
	}
	if _, ok := p.Quarantine.(interface{ encryptedEvidenceStore() }); !ok {
		return ScanPending, errors.New("evidence quarantine must use authenticated encryption at rest")
	}
	if _, ok := p.Clean.(interface{ encryptedEvidenceStore() }); !ok {
		return ScanPending, errors.New("clean evidence storage must use authenticated encryption at rest")
	}
	if qRoot, cRoot := evidenceStorageRoot(p.Quarantine), evidenceStorageRoot(p.Clean); qRoot != "" && qRoot == cRoot {
		return ScanPending, errors.New("quarantine and clean evidence storage must be separate")
	}
	if expected.Size <= 0 || expected.Size > MaxEvidenceBytes || expected.MediaType == "" {
		return ScanPending, errors.New("pending evidence manifest metadata is invalid")
	}

	// A prior worker may have promoted the object before a database transaction
	// failed. Verify that clean copy and finish the transition idempotently.
	cleanReader, cleanOpenErr := p.Clean.Open(ctx, objectKey)
	if cleanOpenErr == nil {
		info, inspectErr := inspectEvidence(cleanReader)
		closeErr := cleanReader.Close()
		if inspectErr != nil {
			return ScanPending, fmt.Errorf("verify existing clean evidence: %w", inspectErr)
		}
		if closeErr != nil {
			return ScanPending, fmt.Errorf("close existing clean evidence: %w", closeErr)
		}
		if !sameEvidenceInfo(info, expected) {
			return ScanPending, errors.New("existing clean evidence does not match its manifest")
		}
		if err := p.Quarantine.Delete(ctx, objectKey); err != nil && !errors.Is(err, os.ErrNotExist) {
			return ScanPending, fmt.Errorf("remove redundant quarantine evidence: %w", err)
		}
		return ScanClean, nil
	}
	if !errors.Is(cleanOpenErr, os.ErrNotExist) {
		return ScanPending, fmt.Errorf("open possible clean evidence copy: %w", cleanOpenErr)
	}

	quarantined, err := p.Quarantine.Open(ctx, objectKey)
	if err != nil {
		return ScanPending, fmt.Errorf("open pending quarantined evidence: %w", err)
	}
	clean, scanErr := p.Scanner.Scan(ctx, quarantined)
	_, drainErr := io.Copy(io.Discard, quarantined)
	closeErr := quarantined.Close()
	if scanErr != nil {
		return ScanPending, fmt.Errorf("retry evidence scan: %w", scanErr)
	}
	if drainErr != nil {
		return ScanPending, fmt.Errorf("verify quarantined evidence stream after retry scan: %w", drainErr)
	}
	if closeErr != nil {
		return ScanPending, fmt.Errorf("close quarantined evidence after retry scan: %w", closeErr)
	}
	if !clean {
		return ScanRejected, nil
	}

	quarantined, err = p.Quarantine.Open(ctx, objectKey)
	if err != nil {
		return ScanPending, fmt.Errorf("reopen pending quarantined evidence: %w", err)
	}
	cleanInfo, copyErr := p.Clean.Put(ctx, objectKey, quarantined, MaxEvidenceBytes)
	closeErr = quarantined.Close()
	if copyErr != nil {
		return ScanPending, fmt.Errorf("promote retried evidence: %w", copyErr)
	}
	if closeErr != nil {
		_ = p.Clean.Delete(context.Background(), objectKey)
		return ScanPending, fmt.Errorf("close quarantine source after retry promotion: %w", closeErr)
	}
	if !sameEvidenceInfo(cleanInfo, expected) {
		_ = p.Clean.Delete(context.Background(), objectKey)
		return ScanPending, errors.New("evidence integrity changed during retry promotion")
	}
	if err := p.Quarantine.Delete(ctx, objectKey); err != nil {
		return ScanPending, fmt.Errorf("remove quarantine copy after retry promotion: %w", err)
	}
	return ScanClean, nil
}

func inspectEvidence(source io.Reader) (ObjectInfo, error) {
	var info ObjectInfo
	inspector := &evidenceInspector{digest: sha256.New()}
	if _, err := io.Copy(inspector, source); err != nil {
		return info, err
	}
	if inspector.size == 0 {
		return info, ErrEmptyEvidence
	}
	info.Size = inspector.size
	info.MediaType = DetectMediaType(inspector.prefix)
	if info.MediaType == "" {
		return info, ErrUnsupportedEvidenceType
	}
	copy(info.SHA256[:], inspector.digest.Sum(nil))
	return info, nil
}

type evidenceInspector struct {
	digest hash.Hash
	prefix []byte
	size   int64
}

func (w *evidenceInspector) Write(data []byte) (int, error) {
	if w.size+int64(len(data)) > MaxEvidenceBytes {
		return 0, ErrEvidenceTooLarge
	}
	_, _ = w.digest.Write(data)
	if len(w.prefix) < 512 {
		remaining := 512 - len(w.prefix)
		if len(data) < remaining {
			remaining = len(data)
		}
		w.prefix = append(w.prefix, data[:remaining]...)
	}
	w.size += int64(len(data))
	return len(data), nil
}

func sameEvidenceInfo(first, second ObjectInfo) bool {
	return first.Size == second.Size && first.SHA256 == second.SHA256 && first.MediaType == second.MediaType
}
