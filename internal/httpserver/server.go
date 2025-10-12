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
	// DefaultPort exposes the canonical port the UI binds to when PORT is unset.
	DefaultPort = "8055"

	templateDirEnv  = "TEMPLATE_DIR"
	templatePattern = "*.tmpl"
)

// Server orchestrates routing, templates, configuration and downstream clients.
type Server struct {
	router    *http.ServeMux
	wrapped   http.Handler
	templates *template.Template

	mu   sync.RWMutex
	cfg  *config.Config
	rad  *radarr.Client
	meta *analyze.Service
}

// New constructs the HTTP server, loading configuration, templates, and routes.
func New() (*Server, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	templates, err := loadTemplates()
	if err != nil {
		return nil, err
	}

	srv := &Server{
		router:    http.NewServeMux(),
		templates: templates,
		cfg:       cfg,
	}
	srv.registerRoutes()
	srv.rebuildIntegrations()
	srv.wrapped = srv.withMiddlewares(srv.router)

	return srv, nil
}

// Handler exposes the fully wrapped handler chain.
func (s *Server) Handler() http.Handler {
	if s.wrapped != nil {
		return s.wrapped
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
	})
}

// Router returns the bare mux for callers that want to mount custom middleware.
func (s *Server) Router() http.Handler {
	if s.router != nil {
		return s.router
	}
	return http.NewServeMux()
}

// ServeHTTP lets Server satisfy http.Handler directly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Handler().ServeHTTP(w, r)
}

// ResolvePort returns the port to bind to, preferring PORT and falling back to DefaultPort.
func ResolvePort() string {
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		return p
	}
	return DefaultPort
}

// ListenAddr returns the address string suitable for net/http servers.
func ListenAddr() string {
	port := ResolvePort()
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func (s *Server) registerRoutes() {
	if s.router == nil {
		s.router = http.NewServeMux()
	}

	s.router.Handle("/", methodHandler(http.MethodGet, s.handleDashboard))
	s.router.Handle("/movies", methodHandler(http.MethodGet, s.handleMovies))
	s.router.Handle("/healthz", methodHandler(http.MethodGet, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	s.router.Handle("/settings", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.handleSettingsGet(w, r)
		case http.MethodPost:
			s.handleSettingsPost(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
}

func (s *Server) withMiddlewares(next http.Handler) http.Handler {
	return recoverMiddleware(logMiddleware(mwNoCache(next)))
}

func (s *Server) rebuildIntegrations() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rebuildIntegrationsLocked()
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

func (s *Server) updateConfig(update func(cfg *config.Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg == nil {
		s.cfg = &config.Config{}
	}
	update(s.cfg)
	if err := s.cfg.Save(); err != nil {
		return err
	}

	s.rebuildIntegrationsLocked()
	return nil
}

func (s *Server) rebuildIntegrationsLocked() {
	s.rad = nil
	s.meta = nil

	if s.cfg == nil {
		return
	}

	if s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		client, err := radarr.NewClient(s.cfg.RadarrURL, s.cfg.RadarrKey)
		if err != nil {
			log.Printf("radarr: %v", err)
		} else {
			s.rad = client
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

	s.meta = analyze.NewService(tmdbClient, omdbClient)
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

func loadTemplates() (*template.Template, error) {
	var errorsList []string
	for _, dir := range candidateTemplateDirs() {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}

		pattern := filepath.Join(dir, templatePattern)
		tpl, err := template.ParseGlob(pattern)
		if err == nil {
			log.Printf("httpserver: using templates from %s", dir)
			return tpl, nil
		}
		errorsList = append(errorsList, fmt.Sprintf("%s: %v", dir, err))
	}

	if len(errorsList) == 0 {
		checkedDirs := strings.Join(candidateTemplateDirs(), ", ")
		return nil, fmt.Errorf("httpserver: no template directories located; checked %s", checkedDirs)
	}
	return nil, fmt.Errorf("httpserver: unable to parse templates (%s)", strings.Join(errorsList, "; "))
}

func candidateTemplateDirs() []string {
	dirs := []string{}
	if envDir := strings.TrimSpace(os.Getenv(templateDirEnv)); envDir != "" {
		dirs = append(dirs, envDir)
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "web", "templates"))
	}
	dirs = append(dirs, filepath.Join("web", "templates"))
	return dedupeStrings(dirs)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// mwNoCache disables client-side caching so UI updates are immediately visible.
func mwNoCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Surrogate-Control", "no-store")
		next.ServeHTTP(w, r)
	})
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
