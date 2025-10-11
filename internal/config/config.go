package config

import (
	"errors"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds persistent app settings.
type Config struct {
	RadarrURL string `yaml:"radarr_url"`
	RadarrKey string `yaml:"radarr_apikey"`
}

// Path where we store the YAML file.
// Adjust if you prefer a different location.
func path() (string, error) {
	dir := filepath.Join(".", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads config from file; if missing, it also seeds from env vars.
func Load() (*Config, error) {
	cfg := &Config{
		RadarrURL: os.Getenv("RADARR_URL"),
		RadarrKey: os.Getenv("RADARR_APIKEY"),
	}

	p, err := path()
	if err != nil {
		return nil, err
	}

	// If the file doesn't exist, return whatever we have (possibly env seeded).
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, err
	}

	if len(b) > 0 {
		if err := yaml.Unmarshal(b, cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// Save writes the current config to disk (YAML).
func (c *Config) Save() error {
	p, err := path()
	if err != nil {
		return err
	}
	out, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(p, out, 0o644)
}
