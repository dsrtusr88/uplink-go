package main

import (
	"log"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	srv, err := httpserver.New()
	if err != nil {
		log.Fatalf("init http server: %v", err)
	}

	// Most implementations expose Run().
	if err := srv.Run(); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
