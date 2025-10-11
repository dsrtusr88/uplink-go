package main

import (
	"log"
	"net/http"
	"os"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	// New returns (something, error) — capture both.
	srv, err := httpserver.New()
	if err != nil {
		log.Fatalf("init http server: %v", err)
	}

	addr := ":" + getenv("PORT", "8080")
	log.Printf("listening on %s", addr)

	// Serve using the standard library. This works if srv implements http.Handler.
	if err := http.ListenAndServe(addr, srv); err != nil {
		log.Fatalf("http serve: %v", err)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
