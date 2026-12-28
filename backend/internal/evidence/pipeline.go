package evidence

import (
	"context"
	"errors"
	"fmt"
	"io"
)

type ScanStatus string

const (
	ScanPending  ScanStatus = "pending"
	ScanClean    ScanStatus = "clean"
	ScanRejected ScanStatus = "rejected"
)

type ProcessResult struct {
	ObjectKey string
	Status    ScanStatus
	Info      ObjectInfo
}

type Processor struct {
	Quarantine ObjectStore
	Clean       ObjectStore
	Scanner     Scanner
}

func (p Processor) Ingest(ctx context.Context, source io.Reader) (ProcessResult, error) {
	result := ProcessResult{Status: ScanPending}
	if p.Quarantine == nil || p.Clean == nil || p.Scanner == nil {
		return result, errors.New("evidence quarantine, clean storage, and malware scanner are required")
	}
	if _, ok := p.Quarantine.(interface{ encryptedEvidenceStore() }); !ok {
		return result, errors.New("evidence quarantine must use authenticated encryption at rest")
	}
	if _, ok := p.Clean.(interface{ encryptedEvidenceStore() }); !ok {
		return result, errors.New("clean evidence storage must use authenticated encryption at rest")
	}
	quarantineRoot := evidenceStorageRoot(p.Quarantine)
	cleanRoot := evidenceStorageRoot(p.Clean)
	if quarantineRoot != "" && quarantineRoot == cleanRoot {
		return result, errors.New("quarantine and clean evidence storage must be separate")
	}
	quarantineKey, err := NewObjectKey()
	if err != nil {
		return result, err
	}
	info, err := p.Quarantine.Put(ctx, quarantineKey, source, MaxEvidenceBytes)
	if err != nil {
		return result, err
	}
	result.ObjectKey = quarantineKey
	result.Info = info

	quarantined, err := p.Quarantine.Open(ctx, quarantineKey)
	if err != nil {
		return result, fmt.Errorf("open quarantined evidence: %w", err)
	}
	clean, scanErr := p.Scanner.Scan(ctx, quarantined)
	_, drainErr := io.Copy(io.Discard, quarantined)
	closeErr := quarantined.Close()
	if scanErr != nil {
		return result, fmt.Errorf("evidence scan unavailable; object remains quarantined: %w", scanErr)
	}
	if drainErr != nil {
		return result, fmt.Errorf("verify quarantined evidence stream after scan: %w", drainErr)
	}
	if closeErr != nil {
		return result, fmt.Errorf("close quarantined evidence after scan: %w", closeErr)
	}
	if !clean {
		result.Status = ScanRejected
		return result, nil
	}

	cleanKey, err := NewObjectKey()
	if err != nil {
		return result, err
	}
	quarantined, err = p.Quarantine.Open(ctx, quarantineKey)
	if err != nil {
		return result, fmt.Errorf("reopen quarantined evidence: %w", err)
	}
	cleanInfo, copyErr := p.Clean.Put(ctx, cleanKey, quarantined, MaxEvidenceBytes)
	closeErr = quarantined.Close()
	if copyErr != nil {
		return result, fmt.Errorf("promote scanned evidence: %w", copyErr)
	}
	if closeErr != nil {
		_ = p.Clean.Delete(context.Background(), cleanKey)
		return result, fmt.Errorf("close quarantined evidence after promotion: %w", closeErr)
	}
	if cleanInfo.Size != info.Size || cleanInfo.SHA256 != info.SHA256 || cleanInfo.MediaType != info.MediaType {
		_ = p.Clean.Delete(context.Background(), cleanKey)
		return result, errors.New("evidence integrity changed during quarantine promotion")
	}
	if err := p.Quarantine.Delete(ctx, quarantineKey); err != nil {
		_ = p.Clean.Delete(context.Background(), cleanKey)
		return result, fmt.Errorf("remove quarantine copy after promotion: %w", err)
	}
	result.ObjectKey = cleanKey
	result.Status = ScanClean
	result.Info = cleanInfo
	return result, nil
}

func evidenceStorageRoot(store ObjectStore) string {
	if rooted, ok := store.(interface{ storageRoot() string }); ok {
		return rooted.storageRoot()
	}
	return ""
}

func (p Processor) KeyVersion() (uint32, bool) {
	quarantine, quarantineOK := p.Quarantine.(*EncryptedStore)
	clean, cleanOK := p.Clean.(*EncryptedStore)
	if !quarantineOK || !cleanOK || quarantine.version == 0 || quarantine.version != clean.version {
		return 0, false
	}
	return quarantine.version, true
}
