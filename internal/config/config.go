package config

import (
	"log"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Radarr struct {
		URL    string `yaml:"url"`
		APIKey string `yaml:"api_key"`
	} `yaml:"radarr"`
}

func defaultConfig() *Config { return &Config{} }

func Load(path string) *Config {
	cfg := defaultConfig()

	b, err := os.ReadFile(path)
	if err != nil {
		log.Printf("config: no existing config at %s (will create on save): %v", path, err)
		return cfg
	}
	if err := yaml.Unmarshal(b, cfg); err != nil {
		log.Printf("config: failed to parse yaml, using defaults: %v", err)
		return defaultConfig()
	}
	return cfg
}

func Save(path string, cfg *Config) error {
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o664)
}
