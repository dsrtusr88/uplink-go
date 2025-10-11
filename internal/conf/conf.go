package conf

import (
	"os"
	"io/ioutil"
	"gopkg.in/yaml.v3"
)

type Config struct {
	RadarrURL string `yaml:"radarr_url"`
	RadarrKey string `yaml:"radarr_apikey"`
}

const DefaultPath = "/data/config.yaml"

func FromEnv() Config {
	return Config{
		RadarrURL: os.Getenv("RADARR_URL"),
		RadarrKey: os.Getenv("RADARR_APIKEY"),
	}
}

func Load(path string) (Config, error) {
	b, err := ioutil.ReadFile(path)
	if err != nil {
		// fall back to env if file missing
		if os.IsNotExist(err) {
			return FromEnv(), nil
		}
		return Config{}, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return Config{}, err
	}
	// If file lacks values, backfill from env
	env := FromEnv()
	if c.RadarrURL == "" { c.RadarrURL = env.RadarrURL }
	if c.RadarrKey == "" { c.RadarrKey = env.RadarrKey }
	return c, nil
}

func Save(path string, c Config) error {
	b, err := yaml.Marshal(&c)
	if err != nil { return err }
	// ensure directory exists
	_ = os.MkdirAll("/data", 0o755)
	return ioutil.WriteFile(path, b, 0o600)
}
