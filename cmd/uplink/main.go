package main

import (
	"log"
	"net/http"
	"os"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	srv := httpserver.New()

	addr := ":5055"
	if v := os.Getenv("PORT"); v != "" {
		addr = ":" + v
	}
	log.Printf("uplink-go listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.Router()))
}
