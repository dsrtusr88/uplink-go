package httpserver

import (
	"embed"
	"html/template"
	"net/http"

	"github.com/dsrtusr88/uplink-go/internal/conf"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
	"github.com/go-chi/chi/v5"
)

//go:embed views/*
var viewsFS embed.FS

type Server struct {
	r    *chi.Mux
	tpl  *template.Template
	cfg  conf.Config
	rad  *radarr.Client
}

func New() *Server {
	cfg, _ := conf.Load(conf.DefaultPath) // load from file, fallback to env
	s := &Server{
		r:   chi.NewRouter(),
		cfg: cfg,
	}
	if cfg.RadarrURL != "" && cfg.RadarrKey != "" {
		s.rad = radarr.New(cfg.RadarrURL, cfg.RadarrKey)
	}
	s.tpl = template.Must(template.ParseFS(viewsFS,
		"views/layout.tmpl",
		"views/dashboard.tmpl",
		"views/movies.tmpl",
		"views/settings.tmpl",
	))
	s.routes()
	return s
}

func (s *Server) Router() http.Handler { return s.r }

func (s *Server) routes() {
	s.r.Get("/", s.handleDashboard)
	s.r.Get("/movies", s.handleMovies)
	s.r.Get("/settings", s.handleSettingsGet)
	s.r.Post("/settings", s.handleSettingsPost) // <— add POST
}

// helper to (re)build radarr client after settings change
func (s *Server) rebuildRadarr() {
	if s.cfg.RadarrURL != "" && s.cfg.RadarrKey != "" {
		s.rad = radarr.New(s.cfg.RadarrURL, s.cfg.RadarrKey)
	} else {
		s.rad = nil
	}
}
