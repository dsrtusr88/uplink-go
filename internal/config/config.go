package config

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const DefaultUploadAssistantPython = "python3"

var DefaultUploadAssistantWorkDir = filepath.Join("third_party", "upload-assistant")

// Config holds persistent app settings.
type Config struct {
	RadarrURL               string `yaml:"radarr_url"`
	RadarrKey               string `yaml:"radarr_apikey"`
	ProwlarrURL             string `yaml:"prowlarr_url"`
	ProwlarrKey             string `yaml:"prowlarr_apikey"`
	QuiURL                  string `yaml:"qui_url"`
	QuiKey                  string `yaml:"qui_apikey"`
	QuiClientName           string `yaml:"qui_client_name"`
	QuiClientKeys           map[int]string
	TMDBKey                 string `yaml:"tmdb_apikey"`
	TMDBRootCA              string `yaml:"tmdb_root_ca"`
	OMDBKey                 string `yaml:"omdb_apikey"`
	IMDbKey                 string `yaml:"imdb_apikey"`
	MediaInfoPath           string `yaml:"mediainfo_path"`
	MediaRoot               string `yaml:"media_root"`
	IncludeMonitored        bool   `yaml:"include_monitored"`
	IncludeUnmonitored      bool   `yaml:"include_unmonitored"`
	IncludeMissing          bool   `yaml:"include_missing"`
	IncludeExisting         bool   `yaml:"include_existing"`
	UploadAssistantEnabled  bool   `yaml:"upload_assistant_enabled"`
	UploadAssistantPython   string `yaml:"upload_assistant_python"`
	UploadAssistantWorkDir  string `yaml:"upload_assistant_workdir"`
	UploadAssistantConfig   string `yaml:"upload_assistant_config_py"`
	UploadAssistantEntries  []UploadAssistantEntry
	UploadAssistantUserArgs string `yaml:"upload_assistant_user_args"`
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
	if resolved, err := ensureWritableConfigDir(dir); err == nil {
		return filepath.Join(resolved, "config.yaml"), nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	fallback := filepath.Join(cwd, "config")
	resolved, err := ensureWritableConfigDir(fallback)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, "config.yaml"), nil
}

func ensureWritableConfigDir(dir string) (string, error) {
	abs := dir
	if !filepath.IsAbs(abs) {
		resolved, err := filepath.Abs(abs)
		if err != nil {
			return "", err
		}
		abs = resolved
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	probe := filepath.Join(abs, ".write_test")
	if err := os.WriteFile(probe, []byte{}, 0o600); err != nil {
		return "", err
	}
	if err := os.Remove(probe); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return abs, nil
}

// Load reads config from file; if missing, it also seeds from env vars.
func Load() (*Config, error) {
	cfg := &Config{
		RadarrURL:              os.Getenv("RADARR_URL"),
		RadarrKey:              os.Getenv("RADARR_APIKEY"),
		ProwlarrURL:            os.Getenv("PROWLARR_URL"),
		ProwlarrKey:            os.Getenv("PROWLARR_APIKEY"),
		QuiURL:                 os.Getenv("QUI_URL"),
		QuiKey:                 os.Getenv("QUI_APIKEY"),
		QuiClientName:          "Uplink",
		TMDBKey:                os.Getenv("TMDB_APIKEY"),
		TMDBRootCA:             os.Getenv("TMDB_ROOT_CA"),
		OMDBKey:                os.Getenv("OMDB_APIKEY"),
		IMDbKey:                os.Getenv("IMDB_APIKEY"),
		MediaInfoPath:          os.Getenv("MEDIAINFO_PATH"),
		MediaRoot:              "/media",
		IncludeMonitored:       true,
		IncludeUnmonitored:     true,
		IncludeMissing:         true,
		IncludeExisting:        true,
		UploadAssistantPython:  DefaultUploadAssistantPython,
		UploadAssistantWorkDir: DefaultUploadAssistantWorkDir,
	}

	if v := strings.TrimSpace(os.Getenv("UPLOAD_ASSISTANT_ENABLED")); v != "" {
		if b, ok := parseBool(v); ok {
			cfg.UploadAssistantEnabled = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("UPLOAD_ASSISTANT_PYTHON")); v != "" {
		cfg.UploadAssistantPython = v
	}
	if v := strings.TrimSpace(os.Getenv("UPLOAD_ASSISTANT_WORKDIR")); v != "" {
		cfg.UploadAssistantWorkDir = v
	}
	if v := strings.TrimSpace(os.Getenv("QUI_CLIENT_NAME")); v != "" {
		cfg.QuiClientName = v
	}
	if v := strings.TrimSpace(os.Getenv("QUI_CLIENT_KEYS")); v != "" {
		var parsed map[string]string
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			cfg.QuiClientKeys = make(map[int]string, len(parsed))
			for key, value := range parsed {
				if id, err := strconv.Atoi(key); err == nil {
					cfg.QuiClientKeys[id] = value
				}
			}
		}
	}
	if v := os.Getenv("UPLOAD_ASSISTANT_CONFIG_PY"); v != "" {
		cfg.UploadAssistantConfig = normalizeMultilineValue(v)
	}
	if v := os.Getenv("UPLOAD_ASSISTANT_USER_ARGS"); v != "" {
		cfg.UploadAssistantUserArgs = normalizeMultilineValue(v)
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_ROOT")); v != "" {
		cfg.MediaRoot = v
	}
	if v := os.Getenv("TMDB_ROOT_CA"); strings.TrimSpace(v) != "" {
		cfg.TMDBRootCA = normalizeMultilineValue(v)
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
	cfg.MediaInfoPath = strings.TrimSpace(cfg.MediaInfoPath)
	if strings.TrimSpace(cfg.MediaRoot) == "" {
		cfg.MediaRoot = "/media"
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
		fmt.Sprintf("prowlarr_url: %s", strings.TrimSpace(c.ProwlarrURL)),
		fmt.Sprintf("prowlarr_apikey: %s", strings.TrimSpace(c.ProwlarrKey)),
	}
	if strings.TrimSpace(c.QuiURL) != "" {
		lines = append(lines, fmt.Sprintf("qui_url: %s", strings.TrimSpace(c.QuiURL)))
	}
	if strings.TrimSpace(c.QuiKey) != "" {
		lines = append(lines, fmt.Sprintf("qui_apikey: %s", strings.TrimSpace(c.QuiKey)))
	}
	if strings.TrimSpace(c.QuiClientName) != "" && c.QuiClientName != "Uplink" {
		lines = append(lines, fmt.Sprintf("qui_client_name: %s", strings.TrimSpace(c.QuiClientName)))
	}
	if c.TMDBKey != "" {
		lines = append(lines, fmt.Sprintf("tmdb_apikey: %s", strings.TrimSpace(c.TMDBKey)))
	}
	if trimmed := strings.TrimSpace(c.TMDBRootCA); trimmed != "" {
		normalized := strings.ReplaceAll(trimmed, "\r\n", "\n")
		normalized = strings.ReplaceAll(normalized, "\r", "\n")
		if strings.Contains(normalized, "\n") {
			lines = append(lines, "tmdb_root_ca: |")
			for _, line := range strings.Split(normalized, "\n") {
				lines = append(lines, "  "+line)
			}
		} else {
			lines = append(lines, fmt.Sprintf("tmdb_root_ca: %s", normalized))
		}
	}
	if c.OMDBKey != "" {
		lines = append(lines, fmt.Sprintf("omdb_apikey: %s", strings.TrimSpace(c.OMDBKey)))
	}
	if c.IMDbKey != "" {
		lines = append(lines, fmt.Sprintf("imdb_apikey: %s", strings.TrimSpace(c.IMDbKey)))
	}
	if strings.TrimSpace(c.MediaInfoPath) != "" {
		lines = append(lines, fmt.Sprintf("mediainfo_path: %s", strings.TrimSpace(c.MediaInfoPath)))
	}
	if strings.TrimSpace(c.MediaRoot) != "" {
		lines = append(lines, fmt.Sprintf("media_root: %s", strings.TrimSpace(c.MediaRoot)))
	}
	lines = append(lines,
		fmt.Sprintf("include_monitored: %t", c.IncludeMonitored),
		fmt.Sprintf("include_unmonitored: %t", c.IncludeUnmonitored),
		fmt.Sprintf("include_missing: %t", c.IncludeMissing),
		fmt.Sprintf("include_existing: %t", c.IncludeExisting),
	)
	lines = append(lines,
		fmt.Sprintf("upload_assistant_enabled: %t", c.UploadAssistantEnabled),
		fmt.Sprintf("upload_assistant_python: %s", strings.TrimSpace(c.UploadAssistantPython)),
		fmt.Sprintf("upload_assistant_workdir: %s", strings.TrimSpace(c.UploadAssistantWorkDir)),
	)

	entriesJSON, err := MarshalUploadAssistantEntries(c.UploadAssistantEntries)
	if err != nil {
		return err
	}
	wroteEntries := false
	if strings.TrimSpace(entriesJSON) != "" {
		wroteEntries = true
		lines = append(lines, "upload_assistant_config_entries: |")
		for _, line := range strings.Split(entriesJSON, "\n") {
			lines = append(lines, "  "+line)
		}
	}
	if strings.TrimSpace(c.UploadAssistantConfig) != "" && !wroteEntries {
		lines = append(lines, "upload_assistant_config_py: |")
		for _, line := range strings.Split(c.UploadAssistantConfig, "\n") {
			lines = append(lines, "  "+line)
		}
	}
	if strings.TrimSpace(c.UploadAssistantUserArgs) != "" {
		lines = append(lines, "upload_assistant_user_args: |")
		for _, line := range strings.Split(c.UploadAssistantUserArgs, "\n") {
			lines = append(lines, "  "+line)
		}
	}
	if len(c.QuiClientKeys) > 0 {
		encoded, err := json.Marshal(c.QuiClientKeys)
		if err != nil {
			return err
		}
		lines = append(lines, "qui_client_keys: |")
		for _, line := range strings.Split(string(encoded), "\n") {
			lines = append(lines, "  "+line)
		}
	}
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
	var (
		blockKey   string
		blockLines []string
	)
	var blockErr error
	flushBlock := func() {
		if blockKey == "" {
			return
		}
		joined := strings.Join(blockLines, "\n")
		switch blockKey {
		case "upload_assistant_config_py":
			cfg.UploadAssistantConfig = strings.TrimRight(joined, "\n")
		case "upload_assistant_user_args":
			cfg.UploadAssistantUserArgs = strings.TrimRight(joined, "\n")
		case "upload_assistant_config_entries":
			entries, err := UnmarshalUploadAssistantEntries(joined)
			if err != nil {
				blockErr = fmt.Errorf("parse upload assistant entries: %w", err)
			} else {
				cfg.UploadAssistantEntries = entries
			}
		case "qui_client_keys":
			if strings.TrimSpace(joined) == "" {
				cfg.QuiClientKeys = nil
				break
			}
			var parsed map[string]string
			if err := json.Unmarshal([]byte(joined), &parsed); err != nil {
				blockErr = fmt.Errorf("parse qui client keys: %w", err)
				break
			}
			if cfg.QuiClientKeys == nil {
				cfg.QuiClientKeys = make(map[int]string, len(parsed))
			}
			for key, value := range parsed {
				if id, err := strconv.Atoi(key); err == nil {
					cfg.QuiClientKeys[id] = value
				}
			}
		}
		blockKey = ""
		blockLines = blockLines[:0]
	}
	for scanner.Scan() {
		rawLine := scanner.Text()
		trimmed := strings.TrimSpace(rawLine)
		if blockKey != "" {
			if trimmed == "" {
				blockLines = append(blockLines, "")
				continue
			}
			if strings.HasPrefix(rawLine, "  ") || strings.HasPrefix(rawLine, "\t") {
				line := strings.TrimPrefix(rawLine, "  ")
				line = strings.TrimPrefix(line, "\t")
				blockLines = append(blockLines, line)
				continue
			}
			flushBlock()
			if blockErr != nil {
				return blockErr
			}
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		parts := strings.SplitN(trimmed, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if value == "|" {
			blockKey = strings.ToLower(key)
			blockLines = blockLines[:0]
			continue
		}
		value = strings.Trim(value, "\"'")
		switch strings.ToLower(key) {
		case "radarr_url":
			cfg.RadarrURL = value
		case "radarr_apikey":
			cfg.RadarrKey = value
		case "prowlarr_url":
			cfg.ProwlarrURL = value
		case "prowlarr_apikey":
			cfg.ProwlarrKey = value
		case "qui_url":
			cfg.QuiURL = value
		case "qui_apikey":
			cfg.QuiKey = value
		case "qui_client_name":
			if value != "" {
				cfg.QuiClientName = value
			}
		case "tmdb_apikey":
			cfg.TMDBKey = value
		case "tmdb_root_ca":
			cfg.TMDBRootCA = normalizeMultilineValue(value)
		case "omdb_apikey":
			cfg.OMDBKey = value
		case "imdb_apikey":
			cfg.IMDbKey = value
		case "mediainfo_path":
			cfg.MediaInfoPath = value
		case "media_root":
			if value != "" {
				cfg.MediaRoot = value
			}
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
		case "upload_assistant_enabled":
			if v, ok := parseBool(value); ok {
				cfg.UploadAssistantEnabled = v
			}
		case "upload_assistant_python":
			cfg.UploadAssistantPython = value
		case "upload_assistant_workdir":
			cfg.UploadAssistantWorkDir = value
		case "upload_assistant_config_py":
			cfg.UploadAssistantConfig = value
		case "upload_assistant_config_entries":
			entries, err := UnmarshalUploadAssistantEntries(value)
			if err != nil {
				return fmt.Errorf("parse upload assistant entries: %w", err)
			}
			cfg.UploadAssistantEntries = entries
		case "upload_assistant_user_args":
			cfg.UploadAssistantUserArgs = value
		case "qui_client_keys":
			if value == "" {
				cfg.QuiClientKeys = nil
				break
			}
			var parsed map[string]string
			if err := json.Unmarshal([]byte(value), &parsed); err != nil {
				return fmt.Errorf("parse qui client keys: %w", err)
			}
			cfg.QuiClientKeys = make(map[int]string, len(parsed))
			for key, v := range parsed {
				if id, err := strconv.Atoi(key); err == nil {
					cfg.QuiClientKeys[id] = v
				}
			}
		}
	}
	flushBlock()
	if blockErr != nil {
		return blockErr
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

func normalizeMultilineValue(raw string) string {
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = strings.ReplaceAll(raw, "\\n", "\n")
	return strings.TrimRight(raw, "\n")
}
