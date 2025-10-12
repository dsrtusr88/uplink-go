package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config holds persistent app settings.
type Config struct {
	RadarrURL          string `yaml:"radarr_url"`
	RadarrKey          string `yaml:"radarr_apikey"`
	TPDBKey            string `yaml:"tpdb_apikey"`
	TMDBKey            string `yaml:"tmdb_apikey"`
	OMDBKey            string `yaml:"omdb_apikey"`
	IMDbKey            string `yaml:"imdb_apikey"`
	IncludeMonitored   bool   `yaml:"include_monitored"`
	IncludeUnmonitored bool   `yaml:"include_unmonitored"`
	IncludeMissing     bool   `yaml:"include_missing"`
	IncludeExisting    bool   `yaml:"include_existing"`
}

// Path where we store the YAML file.
// Adjust if you prefer a different location.
func path() (string, error) {
	if override := strings.TrimSpace(os.Getenv("UPLINK_CONFIG_PATH")); override != "" {
		dir := filepath.Dir(override)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		return override, nil
	}

	dir := filepath.Join(string(os.PathSeparator), "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads config from file; if missing, it also seeds from env vars.
func Load() (*Config, error) {
	cfg := &Config{
		RadarrURL:          os.Getenv("RADARR_URL"),
		RadarrKey:          os.Getenv("RADARR_APIKEY"),
		TPDBKey:            os.Getenv("TPDB_APIKEY"),
		TMDBKey:            os.Getenv("TMDB_APIKEY"),
		OMDBKey:            os.Getenv("OMDB_APIKEY"),
		IMDbKey:            os.Getenv("IMDB_APIKEY"),
		IncludeMonitored:   true,
		IncludeUnmonitored: true,
		IncludeMissing:     true,
		IncludeExisting:    true,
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
		if err := parseConfig(b, cfg); err != nil {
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
	buf := &bytes.Buffer{}
	writer := bufio.NewWriter(buf)
	lines := []string{
		fmt.Sprintf("radarr_url: %s", strings.TrimSpace(c.RadarrURL)),
		fmt.Sprintf("radarr_apikey: %s", strings.TrimSpace(c.RadarrKey)),
	}
	if c.TPDBKey != "" {
		lines = append(lines, fmt.Sprintf("tpdb_apikey: %s", strings.TrimSpace(c.TPDBKey)))
	}
	if c.TMDBKey != "" {
		lines = append(lines, fmt.Sprintf("tmdb_apikey: %s", strings.TrimSpace(c.TMDBKey)))
	}
	if c.OMDBKey != "" {
		lines = append(lines, fmt.Sprintf("omdb_apikey: %s", strings.TrimSpace(c.OMDBKey)))
	}
	if c.IMDbKey != "" {
		lines = append(lines, fmt.Sprintf("imdb_apikey: %s", strings.TrimSpace(c.IMDbKey)))
	}
	lines = append(lines,
		fmt.Sprintf("include_monitored: %t", c.IncludeMonitored),
		fmt.Sprintf("include_unmonitored: %t", c.IncludeUnmonitored),
		fmt.Sprintf("include_missing: %t", c.IncludeMissing),
		fmt.Sprintf("include_existing: %t", c.IncludeExisting),
	)
	for _, line := range lines {
		if _, err := writer.WriteString(line + "\n"); err != nil {
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	return os.WriteFile(p, buf.Bytes(), 0o644)
}

func parseConfig(data []byte, cfg *Config) error {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, "\"'")
		switch strings.ToLower(key) {
		case "radarr_url":
			cfg.RadarrURL = value
		case "radarr_apikey":
			cfg.RadarrKey = value
		case "tpdb_apikey":
			cfg.TPDBKey = value
		case "tmdb_apikey":
			cfg.TMDBKey = value
		case "omdb_apikey":
			cfg.OMDBKey = value
		case "imdb_apikey":
			cfg.IMDbKey = value
		case "include_monitored":
			if v, ok := parseBool(value); ok {
				cfg.IncludeMonitored = v
			}
		case "include_unmonitored":
			if v, ok := parseBool(value); ok {
				cfg.IncludeUnmonitored = v
			}
		case "include_missing":
			if v, ok := parseBool(value); ok {
				cfg.IncludeMissing = v
			}
		case "include_existing":
			if v, ok := parseBool(value); ok {
				cfg.IncludeExisting = v
			}
		}
	}
	return scanner.Err()
}

func parseBool(value string) (bool, bool) {
	lower := strings.ToLower(value)
	switch lower {
	case "true", "yes", "1", "on":
		return true, true
	case "false", "no", "0", "off":
		return false, true
	default:
		return false, false
	}
}
