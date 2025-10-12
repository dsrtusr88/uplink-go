package main

import (
	"log"
	"net/http"
	"os"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	srv, err := httpserver.New()
	if err != nil {
		log.Fatalf("init http server: %v", err)
	}

	h := extractHandler(srv)
	addr := ":" + getenv("PORT", "8055")

	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, h))
}

// -------- helpers --------

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// extractHandler obtains an http.Handler from the returned server while
// remaining tolerant to different implementations that may expose Handler or
// Router accessors.
func extractHandler(srv any) http.Handler {
	if srv == nil {
		log.Fatal("httpserver.New() returned a nil server")
	}

	if h, ok := srv.(http.Handler); ok && h != nil {
		return h
	}

	type handlerProvider interface{ Handler() http.Handler }
	if hp, ok := srv.(handlerProvider); ok {
		if hp == nil {
			log.Fatal("httpserver.New() returned a nil server")
		}
		if h := hp.Handler(); h != nil {
			return h
		}
		log.Fatal("httpserver.Server Handler() returned nil")
	}

	type routerProvider interface{ Router() http.Handler }
	if rp, ok := srv.(routerProvider); ok {
		if rp == nil {
			log.Fatal("httpserver.New() returned a nil server")
		}
		if h := rp.Router(); h != nil {
			return h
		}
		log.Fatal("httpserver.Server Router() returned nil")
	}

	log.Fatal("httpserver.Server doesn't expose an http.Handler. Add a Handler() or Router() method.")
	return nil
}
