package httpserver

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/omdb"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
	"github.com/dsrtusr88/uplink-go/internal/tmdb"
)

const (
	defaultPort     = "8055"
	templateDirEnv  = "TEMPLATE_DIR"
	templatePattern = "*.tmpl"
)

// Server owns the router, templates, config and optional Radarr/metadata clients.
type Server struct {
	mu      sync.RWMutex
	mux     *http.ServeMux
	handler http.Handler
	tpl     *template.Template
	cfg     *config.Config
	rad     *radarr.Client
	meta    *analyze.Service
}

// New builds a server, loads templates & config, and wires routes.
func New() (*Server, error) {
	// Load config (from file/env)
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	tpl, err := parseTemplates()
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	s := &Server{
		mux: mux,
		tpl: tpl,
		cfg: cfg,
	}

	// Build clients based on existing config.
	s.rebuildIntegrations()

	mux.Handle("/", methodHandler(http.MethodGet, s.handleDashboard))
	mux.Handle("/movies", methodHandler(http.MethodGet, s.handleMovies))
	mux.Handle("/settings", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.handleSettingsGet(w, r)
		case http.MethodPost:
			s.handleSettingsPost(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	mux.Handle("/healthz", methodHandler(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	s.handler = s.withMiddlewares(mux)

	return s, nil
}

// Router exposes the http handler so main() can serve it.
func (s *Server) Router() http.Handler {
	return s.handler
}

// Handler mirrors Router to maintain backwards compatibility with previous
// integration points and to make it obvious that Server implements http.Handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ServeHTTP delegates to the composed handler so *Server satisfies
// http.Handler directly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.handler == nil {
		http.NotFound(w, r)
		return
	}
	s.handler.ServeHTTP(w, r)
}

func parseTemplates() (*template.Template, error) {
	dir, err := findTemplateDir()
	if err != nil {
		return nil, err
	}

	pattern := filepath.Join(dir, templatePattern)
	tpl, err := template.ParseGlob(pattern)
	if err != nil {
		return nil, fmt.Errorf("parse templates in %s: %w", dir, err)
	}

	log.Printf("httpserver: using templates from %s", dir)
	return tpl, nil
}

func findTemplateDir() (string, error) {
	checked := make([]string, 0, 3)

	if envDir := strings.TrimSpace(os.Getenv(templateDirEnv)); envDir != "" {
		if info, err := os.Stat(envDir); err == nil && info.IsDir() {
			return envDir, nil
		}
		checked = append(checked, envDir)
	}

	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "web", "templates")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
		checked = append(checked, dir)
	}

	defaultDir := filepath.Join("web", "templates")
	if info, err := os.Stat(defaultDir); err == nil && info.IsDir() {
		return defaultDir, nil
	}
	checked = append(checked, defaultDir)

	if len(checked) == 0 {
		return "", fmt.Errorf("no template search paths configured")
	}

	return "", fmt.Errorf("unable to locate templates, looked in: %s", strings.Join(checked, ", "))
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
func (s *Server) rebuildIntegrations() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg != nil && s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		c, err := radarr.NewClient(s.cfg.RadarrURL, s.cfg.RadarrKey)
		if err != nil {
			log.Printf("radarr: not configured correctly yet: %v", err)
			s.rad = nil
		} else {
			s.rad = c
		}
	} else {
		s.rad = nil
	}

	var tmdbClient *tmdb.Client
	if s.cfg != nil && s.cfg.TMDBKey != "" {
		tmdbClient = tmdb.NewClient(s.cfg.TMDBKey)
	}
	var omdbClient *omdb.Client
	if s.cfg != nil && s.cfg.OMDBKey != "" {
		omdbClient = omdb.NewClient(s.cfg.OMDBKey)
	}
	s.meta = analyze.NewService(tmdbClient, omdbClient)
}

func (s *Server) radarrClient() *radarr.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rad
}

func (s *Server) analyzer() *analyze.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meta
}

func (s *Server) configCopy() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return config.Config{}
	}
	return *s.cfg
}

func (s *Server) updateConfig(updater func(cfg *config.Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg == nil {
		s.cfg = &config.Config{}
	}
	updater(s.cfg)
	if err := s.cfg.Save(); err != nil {
		return err
	}

	// Recreate clients using updated config.
	var radClient *radarr.Client
	var err error
	if s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		radClient, err = radarr.NewClient(s.cfg.RadarrURL, s.cfg.RadarrKey)
		if err != nil {
			log.Printf("radarr: %v", err)
			radClient = nil
		}
	}
	var tmdbClient *tmdb.Client
	if s.cfg.TMDBKey != "" {
		tmdbClient = tmdb.NewClient(s.cfg.TMDBKey)
	}
	var omdbClient *omdb.Client
	if s.cfg.OMDBKey != "" {
		omdbClient = omdb.NewClient(s.cfg.OMDBKey)
	}

	s.rad = radClient
	s.meta = analyze.NewService(tmdbClient, omdbClient)
	return nil
}

func (s *Server) testRadarr(ctx context.Context) (bool, string) {
	client := s.radarrClient()
	if client == nil {
		return false, "Radarr is not configured."
	}

	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	status, err := client.SystemStatus(ctx)
	if err != nil {
		return false, err.Error()
	}
	return true, "Connected to Radarr " + status.Version
}

// Optional helper for selecting a port from env (default 8055).
func Port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return defaultPort
}

// Optional http.Server builder if you need it in main():
func HTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + Port(),
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
	}
}

func (s *Server) withMiddlewares(h http.Handler) http.Handler {
	return recoverMiddleware(logMiddleware(mwNoCache(h)))
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		duration := time.Since(start)
		ip := r.RemoteAddr
		if xfwd := r.Header.Get("X-Forwarded-For"); xfwd != "" {
			ip = xfwd
		}
		log.Printf("%s %s %s %v", ip, r.Method, r.URL.Path, duration)
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func methodHandler(method string, fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		fn(w, r)
	})
}
