package conf

import "os"

type Config struct {
	RadarrURL string
	RadarrKey string
}

func FromEnv() Config {
	return Config{
		RadarrURL: os.Getenv("RADARR_URL"),
		RadarrKey: os.Getenv("RADARR_APIKEY"),
	}
}
