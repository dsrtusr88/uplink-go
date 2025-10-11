package httpserver

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
	"github.com/go-chi/chi/v5"
)

type Server struct {
	cfgPath string
	cfg     *config.Config
	radarr  *radarr.Client
	tmpl    *template.Template
	mu      sync.RWMutex
}

func New(cfg *config.Config, r *radarr.Client, cfgPath string) *Server {
	tmpl := template.Must(template.ParseFS(viewsFS, "views/layout.tmpl", "views/dashboard.tmpl", "views/settings.tmpl"))
	return &Server{cfg: cfg, radarr: r, cfgPath: cfgPath, tmpl: tmpl}
}

func (s *Server) Listen(addr string) error {
	r := chi.NewRouter()

	// UI
	r.Get("/", s.handleDashboard)
	r.Get("/settings", s.handleSettingsGET)
	r.Post("/settings", s.handleSettingsPOST)

	// JSON API
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("OK")) })
	r.Get("/radarr/ping", s.handlePing)
	r.Get("/movies", s.handleMovies)

	// static (none for now – keep 404 clean)
	return http.ListenAndServe(addr, r)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.Radarr.URL) == "" || strings.TrimSpace(s.cfg.Radarr.APIKey) == "" {
		http.Redirect(w, r, "/settings", http.StatusFound)
		return
	}
	data := map[string]any{
		"Title": "Uplink • Dashboard",
	}
	_ = s.tmpl.ExecuteTemplate(w, "layout", data)
}

func (s *Server) handleSettingsGET(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{
		"Title":     "Uplink • Settings",
		"RadarrURL": s.cfg.Radarr.URL,
		"RadarrKey": s.cfg.Radarr.APIKey,
	}
	_ = s.tmpl.ExecuteTemplate(w, "layout", data)
}

func (s *Server) handleSettingsPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400); return
	}
	url := strings.TrimSpace(r.Form.Get("radarr_url"))
	key := strings.TrimSpace(r.Form.Get("radarr_api_key"))

	s.mu.Lock()
	s.cfg.Radarr.URL = strings.TrimRight(url, "/")
	s.cfg.Radarr.APIKey = key
	err := config.Save(s.cfgPath, s.cfg)
	s.radarr = radarr.NewClient(s.cfg.Radarr.URL, s.cfg.Radarr.APIKey)
	s.mu.Unlock()

	if err != nil {
		log.Printf("save config error: %v", err)
		http.Error(w, "failed to save config", 500)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	status, code, err := s.radarr.Ping()
	writeJSON(w, codeFrom(code, err), map[string]any{"status": status, "error": errString(err)})
}

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.Radarr.URL) == "" || strings.TrimSpace(s.cfg.Radarr.APIKey) == "" {
		http.Error(w, "setup required", 400); return
	}
	movies, code, err := s.radarr.Movies()
	writeJSON(w, codeFrom(code, err), map[string]any{"count": len(movies), "movies": movies, "error": errString(err)})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func codeFrom(c int, err error) int { if err != nil && c == 0 { return 500 }; if c == 0 { return 200 }; return c }
func errString(err error) string   { if err == nil { return "" }; return err.Error() }

// --- templates embed ---
type fsLike interface{ Open(name string) (http.File, error); ReadFile(name string) ([]byte, error) }
