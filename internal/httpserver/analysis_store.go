package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/config"
)

const (
	analysisStoreVersion = 1
	analysisStoreFile    = "analysis_cache.json"
)

type persistedAnalysis struct {
	Version         int                      `json:"version"`
	ConfigSignature string                   `json:"config_signature"`
	Entries         map[string]analysisEntry `json:"entries"`
}

type analysisStore struct {
	path string
}

func newAnalysisStore() *analysisStore {
	dir := configDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("httpserver: create analysis cache dir: %v", err)
		return nil
	}
	return &analysisStore{path: filepath.Join(dir, analysisStoreFile)}
}

func (s *analysisStore) Load() (*persistedAnalysis, error) {
	if s == nil || s.path == "" {
		return nil, nil
	}

	b, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read cache: %w", err)
	}
	if len(b) == 0 {
		return &persistedAnalysis{}, nil
	}

	var persisted persistedAnalysis
	if err := json.Unmarshal(b, &persisted); err != nil {
		if !s.shouldQuarantine(err) {
			return nil, fmt.Errorf("decode cache: %w", err)
		}
		moved, moveErr := s.quarantineCorrupt(err)
		if moveErr != nil {
			return nil, fmt.Errorf("decode cache: %w", err)
		}
		log.Printf("httpserver: analysis cache %q is corrupt (moved to %q): %v", s.path, moved, err)
		return nil, nil
	}
	return &persisted, nil
}

func (s *analysisStore) Save(p *persistedAnalysis) error {
	if s == nil || s.path == "" || p == nil {
		return nil
	}

	p.Version = analysisStoreVersion
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create cache dir: %w", err)
	}

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encode cache: %w", err)
	}
	if err := s.atomicWrite(data); err != nil {
		return err
	}
	return nil
}

func (s *analysisStore) Delete() error {
	if s == nil || s.path == "" {
		return nil
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove cache: %w", err)
	}
	return nil
}

func configSignature(cfg config.Config) string {
	parts := []string{
		strings.TrimSpace(cfg.RadarrURL),
		strings.TrimSpace(cfg.RadarrKey),
		strings.TrimSpace(cfg.TMDBKey),
		strings.TrimSpace(cfg.TMDBRootCA),
		strings.TrimSpace(cfg.OMDBKey),
		strings.TrimSpace(cfg.IMDbKey),
		strconv.FormatBool(cfg.IncludeMonitored),
		strconv.FormatBool(cfg.IncludeUnmonitored),
		strconv.FormatBool(cfg.IncludeMissing),
		strconv.FormatBool(cfg.IncludeExisting),
	}
	return strings.Join(parts, "|")
}

func configDir() string {
	if override := strings.TrimSpace(os.Getenv("UPLINK_CONFIG_PATH")); override != "" {
		if dir := filepath.Dir(override); dir != "" {
			return dir
		}
	}
	return filepath.Join(string(os.PathSeparator), "config")
}

func (s *analysisStore) atomicWrite(data []byte) error {
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp cache file: %w", err)
	}

	cleanup := func() {
		_ = os.Remove(tmp.Name())
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("write temp cache: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("sync temp cache: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("chmod temp cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp cache: %w", err)
	}

	if err := os.Rename(tmp.Name(), s.path); err != nil {
		if removeErr := os.Remove(s.path); removeErr == nil || errors.Is(removeErr, os.ErrNotExist) {
			if renameErr := os.Rename(tmp.Name(), s.path); renameErr != nil {
				cleanup()
				return fmt.Errorf("replace cache: %w", renameErr)
			}
			return nil
		}
		cleanup()
		return fmt.Errorf("replace cache: %w", err)
	}
	return nil
}

func (s *analysisStore) quarantineCorrupt(unmarshalErr error) (string, error) {
	if s == nil || s.path == "" {
		return "", unmarshalErr
	}
	dir := filepath.Dir(s.path)
	pattern := filepath.Base(s.path) + ".corrupt-*"
	temp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := temp.Name()
	if err := temp.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Remove(name); err != nil {
		return "", err
	}
	if err := os.Rename(s.path, name); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func (s *analysisStore) shouldQuarantine(err error) bool {
	if err == nil {
		return false
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return true
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "unexpected EOF") || strings.Contains(msg, "invalid character")
}
