package uploadassistant

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/config"
)

// Settings captures the runtime configuration uplink-go needs to launch Upload Assistant.
type Settings struct {
	Enabled  bool
	Python   string
	WorkDir  string
	ConfigPy string
	UserArgs string
}

// FromConfig hydrates Settings from the persisted application config, applying defaults
// when values are missing.
func FromConfig(cfg config.Config) (Settings, error) {
	python := strings.TrimSpace(cfg.UploadAssistantPython)
	if python == "" {
		python = config.DefaultUploadAssistantPython
	}
	workDir := strings.TrimSpace(cfg.UploadAssistantWorkDir)
	if workDir == "" {
		workDir = config.DefaultUploadAssistantWorkDir
	}
	configPy, err := cfg.UploadAssistantConfigPy()
	if err != nil {
		return Settings{}, err
	}
	return Settings{
		Enabled:  cfg.UploadAssistantEnabled,
		Python:   python,
		WorkDir:  workDir,
		ConfigPy: configPy,
		UserArgs: cfg.UploadAssistantUserArgs,
	}, nil
}

// Validate ensures the configuration is complete when Upload Assistant is enabled.
func (s Settings) Validate() error {
	if !s.Enabled {
		return nil
	}
	if strings.TrimSpace(s.Python) == "" {
		return errors.New("upload assistant python executable is required")
	}
	if strings.TrimSpace(s.WorkDir) == "" {
		return errors.New("upload assistant working directory is required")
	}
	if strings.TrimSpace(s.ConfigPy) == "" {
		return errors.New("upload assistant config.py is empty")
	}
	return nil
}

// ConfigPath resolves the on-disk location for data/config.py within the Upload Assistant tree.
func (s Settings) ConfigPath() string {
	return filepath.Join(s.WorkDir, "data", "config.py")
}

// UserArgsPath resolves the on-disk location for data/user_args.json within the Upload Assistant tree.
func (s Settings) UserArgsPath() string {
	return filepath.Join(s.WorkDir, "data", "user_args.json")
}

// Prepare writes config.py and user_args.json (when provided) to the Upload Assistant tree.
func (s Settings) Prepare() error {
	if err := s.Validate(); err != nil {
		return err
	}
	dataDir := filepath.Join(s.WorkDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create upload assistant data dir: %w", err)
	}
	if err := writeOptionalFile(s.ConfigPath(), s.ConfigPy); err != nil {
		return err
	}
	if err := writeOptionalFile(s.UserArgsPath(), s.UserArgs); err != nil {
		return err
	}
	return nil
}

func writeOptionalFile(path, contents string) error {
	trimmed := strings.TrimSpace(contents)
	if trimmed == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", path, err)
		}
		return nil
	}
	normalized := strings.ReplaceAll(contents, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.ReplaceAll(normalized, "\\n", "\n")
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	if err := os.WriteFile(path, []byte(normalized), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
