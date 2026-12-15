package migrate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSortsMigrationsByVersion(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"0002_second.sql": "SELECT 2;",
		"0001_first.sql":  "SELECT 1;",
		"notes.txt":       "ignored",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Version != 1 || got[1].Version != 2 {
		t.Fatalf("unexpected migration order: %#v", got)
	}
	if got[0].SHA256 == "" {
		t.Fatal("expected migration checksum")
	}
}

func TestLoadRejectsInvalidAndDuplicateVersions(t *testing.T) {
	tests := []struct {
		name  string
		files []string
	}{
		{name: "invalid filename", files: []string{"initial.sql"}},
		{name: "duplicate version", files: []string{"1_first.sql", "01_second.sql"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1;"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Load(dir); err == nil {
				t.Fatal("expected migration validation error")
			}
		})
	}
}
