package main

import (
	"log"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	// Server now self-initializes (loads config, builds Radarr client, etc.)
	srv, err := httpserver.New()
	if err != nil {
		log.Fatalf("init http server: %v", err)
	}

	// Start serving (uses internal address/port from config or defaults).
	if err := srv.Start(); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
