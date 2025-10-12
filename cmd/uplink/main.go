package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := httpserver.New()
	if err != nil {
		log.Fatalf("init http server: %v", err)
	}

	h := extractHandler(srv)
	addr := ":" + getenv("PORT", "8080")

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

// Try very hard to obtain an http.Handler from whatever shape httpserver.Server has.
func extractHandler(srv any) http.Handler {
	if srv == nil {
		log.Fatal("httpserver.New() returned a nil server")
	}

	// 1) If srv itself implements http.Handler
	if h, ok := srv.(http.Handler); ok {
		return h
	}

	// 2) If it has a Handler() http.Handler method
	type handlerMethod interface{ Handler() http.Handler }
	if hm, ok := srv.(handlerMethod); ok {
		if h := hm.Handler(); h != nil {
			return h
		}
		log.Fatal("httpserver.Server Handler() returned nil")
	}

	// 3) If it has a Router() http.Handler method
	type routerMethod interface{ Router() http.Handler }
	if rm, ok := srv.(routerMethod); ok {
		if h := rm.Router(); h != nil {
			return h
		}
		log.Fatal("httpserver.Server Router() returned nil")
	}

	// 4) If it has an exported field named Handler or Router that is (or implements) http.Handler
	v := reflect.ValueOf(srv)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			log.Fatal("httpserver.New() returned a nil *Server")
		}
		v = v.Elem()
	}
	if v.IsValid() && v.Kind() == reflect.Struct {
		if h := handlerFromField(v, "Handler"); h != nil {
			return h
		}
	}()

	log.Fatalf("httpserver.Server doesn't expose an http.Handler. " +
		"Add either a ServeHTTP method, a Handler() or Router() method, or an exported Handler/Router field.")
	return nil
}

func handlerFromField(v reflect.Value, name string) http.Handler {
	f := v.FieldByName(name)
	if !f.IsValid() || !f.CanInterface() {
		return nil
	}
	if f.Kind() == reflect.Pointer && f.IsNil() {
		return nil
	}

	val := f.Interface()
	// Direct http.Handler
	if h, ok := val.(http.Handler); ok {
		return h
	}

	rv := reflect.ValueOf(val)
	if !rv.IsValid() {
		return nil
	}
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil
	}
	if rv.CanInterface() {
		if h, ok := rv.Interface().(http.Handler); ok {
			return h
		}
	}
}
