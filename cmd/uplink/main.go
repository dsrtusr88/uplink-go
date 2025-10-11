package main

import (
	"log"
	"net/http"
	"os"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	// httpserver.New likely returns something that implements http.Handler.
	srv := httpserver.New()

	addr := ":" + getenv("PORT", "8080")
	log.Printf("listening on %s", addr)

	// Use the standard library server.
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
