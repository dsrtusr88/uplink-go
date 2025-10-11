package httpserver

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

// Server owns the router, templates, config and optional Radarr client.
type Server struct {
	r   *chi.Mux
	tpl *template.Template
	cfg *config.Config
	rad *radarr.Client
}

// New builds a server, loads templates & config, and wires routes.
func New() (*Server, error) {
	// Load config (from file/env)
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	// Parse templates: expects tmpl files under web/templates
	// (layout.tmpl + others like dashboard.tmpl, movies.tmpl, settings.tmpl)
	tmplDir := filepath.Join("web", "templates")
	tpl, err := template.ParseGlob(filepath.Join(tmplDir, "*.tmpl"))
	if err != nil {
		return nil, err
	}

	s := &Server{
		r:   chi.NewRouter(),
		tpl: tpl,
		cfg: cfg,
	}

	// If we already have Radarr creds in config, build the client.
	s.rebuildRadarr()

	// Middleware
	s.r.Use(middleware.RequestID)
	s.r.Use(middleware.RealIP)
	s.r.Use(middleware.Logger)
	s.r.Use(middleware.Recoverer)
	s.r.Use(mwNoCache)

	// Routes
	s.r.Get("/", s.handleDashboard) // GET dashboard
	s.r.Get("/movies", s.handleMovies)

	// Settings form: GET shows page, POST saves URL/key
	s.r.Get("/settings", s.handleSettingsGet)
	s.r.Post("/settings", s.handleSettingsPost)

	// Simple health
	s.r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	return s, nil
}

// Router exposes the chi router so main() can serve it.
func (s *Server) Router() http.Handler {
	return s.r
}

// mwNoCache disables client-side caching so UI updates show immediately.
func mwNoCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Surrogate-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// rebuildRadarr (re)creates a Radarr client from current config (if present).
func (s *Server) rebuildRadarr() {
	if s.cfg != nil && s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		c, err := radarr.NewClient(s.cfg.RadarrURL, s.cfg.RadarrKey)
		if err != nil {
			log.Printf("radarr: not configured correctly yet: %v", err)
			s.rad = nil
			return
		}
		s.rad = c
	} else {
		s.rad = nil
	}
}

// Optional helper for selecting a port from env (default 5055).
func Port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "5055"
}

// Optional http.Server builder if you need it in main():
func HTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + Port(),
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
	}
}
