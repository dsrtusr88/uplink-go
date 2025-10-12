package httpserver

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
)

func TestAnalysisStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := &analysisStore{path: filepath.Join(dir, analysisStoreFile)}

	original := &persistedAnalysis{
		ConfigSignature: "radarr|apikey",
		Entries: map[string]analysisEntry{
			"1": {
				Complete: true,
				Result: analyze.Result{
					Warnings: nil,
				},
			},
		},
	}

	if err := store.Save(original); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded == nil {
		t.Fatalf("Load() returned nil")
	}
	if loaded.Version != analysisStoreVersion {
		t.Fatalf("Version = %d, want %d", loaded.Version, analysisStoreVersion)
	}
	if loaded.ConfigSignature != original.ConfigSignature {
		t.Fatalf("ConfigSignature = %q, want %q", loaded.ConfigSignature, original.ConfigSignature)
	}
	if len(loaded.Entries) != len(original.Entries) {
		t.Fatalf("Entries length = %d, want %d", len(loaded.Entries), len(original.Entries))
	}
	for key, entry := range original.Entries {
		loadedEntry, ok := loaded.Entries[key]
		if !ok {
			t.Fatalf("missing entry %q", key)
		}
		if loadedEntry.Complete != entry.Complete {
			t.Fatalf("entry %q Complete = %v, want %v", key, loadedEntry.Complete, entry.Complete)
		}
	}
}

func TestAnalysisStoreQuarantineCorrupt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, analysisStoreFile)
	if err := os.WriteFile(path, []byte("{\n  \"entries\": ["), 0o644); err != nil {
		t.Fatalf("write corrupt cache: %v", err)
	}

	store := &analysisStore{path: path}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != nil {
		t.Fatalf("Load() expected nil for corrupt cache, got %+v", loaded)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected cache file to be moved, stat error = %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(dir, analysisStoreFile+".corrupt-*"))
	if err != nil {
		t.Fatalf("glob corrupt files: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected 1 quarantined file, got %d", len(matches))
	}
}
