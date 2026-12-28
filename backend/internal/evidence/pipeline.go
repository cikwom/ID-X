package evidence

import (
	"bytes"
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
	quarantine, quarantineOK := p.Quarantine.(*EncryptedStore)
	clean, cleanOK := p.Clean.(*EncryptedStore)
	if !quarantineOK || !cleanOK {
		return result, errors.New("evidence stores must use authenticated encryption at rest")
	}
	activeVersion, versionOK := p.KeyVersion()
	if !versionOK {
		return result, errors.New("quarantine and clean stores must share the same active encryption key version")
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

	quarantined, err := quarantine.OpenVersion(ctx, quarantineKey, activeVersion)
	if err != nil {
		return result, fmt.Errorf("open quarantined evidence: %w", err)
	}
	cleanScan, scanErr := p.Scanner.Scan(ctx, quarantined)
	closeErr := quarantined.Close()
	if scanErr != nil {
		return result, fmt.Errorf("evidence scan unavailable; object remains quarantined: %w", scanErr)
	}
	if closeErr != nil {
		return result, fmt.Errorf("close quarantined evidence after scan: %w", closeErr)
	}
	if !cleanScan {
		result.Status = ScanRejected
		return result, nil
	}

	if err := quarantine.CopyEncryptedTo(ctx, clean, quarantineKey); err != nil {
		return result, fmt.Errorf("promote scanned encrypted evidence: %w", err)
	}
	cleanReader, err := clean.OpenVersion(ctx, quarantineKey, activeVersion)
	if err != nil {
		_ = p.Clean.Delete(context.Background(), quarantineKey)
		return result, fmt.Errorf("verify promoted encrypted evidence: %w", err)
	}
	verifyErr := verifyEvidenceObject(cleanReader, info)
	closeErr = cleanReader.Close()
	if verifyErr != nil {
		_ = p.Clean.Delete(context.Background(), quarantineKey)
		return result, fmt.Errorf("promoted evidence failed integrity verification: %w", verifyErr)
	}
	if closeErr != nil {
		_ = p.Clean.Delete(context.Background(), quarantineKey)
		return result, fmt.Errorf("close promoted evidence after integrity verification: %w", closeErr)
	}
	if err := p.Quarantine.Delete(ctx, quarantineKey); err != nil {
		_ = p.Clean.Delete(context.Background(), quarantineKey)
		return result, fmt.Errorf("remove quarantine copy after promotion: %w", err)
	}
	result.ObjectKey = quarantineKey
	result.Status = ScanClean
	result.Info = info
	return result, nil
}

func evidenceStorageRoot(store ObjectStore) string {
	if rooted, ok := store.(interface{ storageRoot() string }); ok {
		return rooted.storageRoot()
	}
	return ""
}

func (p Processor) encryptedStores() (*EncryptedStore, *EncryptedStore, bool) {
	quarantine, quarantineOK := p.Quarantine.(*EncryptedStore)
	clean, cleanOK := p.Clean.(*EncryptedStore)
	return quarantine, clean, quarantineOK && cleanOK
}

func (p Processor) KeyVersion() (uint32, bool) {
	quarantine, clean, ok := p.encryptedStores()
	if !ok || quarantine.version == 0 || quarantine.version != clean.version || !p.HasKeyVersion(quarantine.version) {
		return 0, false
	}
	return quarantine.version, true
}

func (p Processor) HasKeyVersion(version uint32) bool {
	quarantine, clean, ok := p.encryptedStores()
	if !ok || !quarantine.HasKeyVersion(version) || !clean.HasKeyVersion(version) {
		return false
	}
	return bytes.Equal(quarantine.keys[version], clean.keys[version])
}

func (p Processor) KeyVersions() []uint32 {
	quarantine, clean, ok := p.encryptedStores()
	if !ok { return nil }
	versions := make([]uint32, 0)
	for _, version := range quarantine.KeyVersions() {
		if clean.HasKeyVersion(version) && bytes.Equal(quarantine.keys[version], clean.keys[version]) {
			versions = append(versions, version)
		}
	}
	return versions
}
