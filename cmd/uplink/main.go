package main

import (
	"log"
	"os"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/httpserver"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

func main() {
	// config file location (writable in container)
	cfgPath := "/data/config.yaml"
	if v := os.Getenv("UPLINK_CONFIG"); v != "" {
		cfgPath = v
	}

	cfg := config.Load(cfgPath) // safe even if file absent
	rClient := radarr.NewClient(cfg.Radarr.URL, cfg.Radarr.APIKey)

	srv := httpserver.New(cfg, rClient, cfgPath)
	log.Printf("uplink-go listening on :5055")
	log.Fatal(srv.Listen(":5055"))
}
