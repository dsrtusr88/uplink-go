package httpserver

import (
	"embed"
	"html/template"
	"net/http"

	"github.com/go-chi/chi/v5"
)

//go:embed views/*
var viewsFS embed.FS

type Server struct {
	r   *chi.Mux
	tpl *template.Template
}

func New() *Server {
	s := &Server{r: chi.NewRouter()}
	s.tpl = template.Must(template.ParseFS(viewsFS,
		"views/layout.tmpl",
		"views/dashboard.tmpl",
	))
	s.routes()
	return s
}

func (s *Server) Router() http.Handler { return s.r }

func (s *Server) routes() {
	s.r.Get("/", s.handleDashboard)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	_ = s.tpl.ExecuteTemplate(w, "dashboard.tmpl", map[string]any{"Title": "Uplink"})
}
