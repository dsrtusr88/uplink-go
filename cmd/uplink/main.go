package main

import (
	"log"
	"net/http"
	"os"
	"reflect"

	"github.com/dsrtusr88/uplink-go/internal/httpserver"
)

func main() {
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
	// 1) If srv itself implements http.Handler
	if h, ok := srv.(http.Handler); ok {
		return h
	}

	// 2) If it has a Handler() http.Handler method
	type handlerMethod interface{ Handler() http.Handler }
	if hm, ok := srv.(handlerMethod); ok {
		return hm.Handler()
	}

	// 3) If it has a Router() http.Handler method
	type routerMethod interface{ Router() http.Handler }
	if rm, ok := srv.(routerMethod); ok {
		return rm.Router()
	}

	// 4) If it has an exported field named Handler or Router that is (or implements) http.Handler
	v := reflect.ValueOf(srv)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.IsValid() && v.Kind() == reflect.Struct {
		if h := handlerFromField(v, "Handler"); h != nil {
			return h
		}
		if h := handlerFromField(v, "Router"); h != nil {
			return h
		}
	}

	log.Fatalf("httpserver.Server doesn't expose an http.Handler. " +
		"Add either a ServeHTTP method, a Handler() or Router() method, or an exported Handler/Router field.")
	return nil
}

func handlerFromField(v reflect.Value, name string) http.Handler {
	f := v.FieldByName(name)
	if !f.IsValid() || !f.CanInterface() {
		return nil
	}
	val := f.Interface()
	// Direct http.Handler
	if h, ok := val.(http.Handler); ok {
		return h
	}
	// Pointer to something that implements http.Handler
	rv := reflect.ValueOf(val)
	if rv.IsValid() && rv.CanInterface() {
		if h, ok := rv.Interface().(http.Handler); ok {
			return h
		}
	}
	return nil
}
