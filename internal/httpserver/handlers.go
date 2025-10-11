package httpserver

import (
	"html/template"
	"net/http"
)

// -- Dashboard --

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	type data struct {
		Title     string
		ConfigSet bool
	}
	d := data{
		Title:     "Dashboard",
		ConfigSet: s.rad != nil,
	}

	if err := s.executeTemplate(w, "dashboard.tmpl", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Movies --

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	type movie struct {
		Title string
		Year  int
	}
	type data struct {
		Title     string
		ConfigSet bool
		Movies    []movie
		Message   string
	}

	d := data{
		Title:     "Movies",
		ConfigSet: s.rad != nil,
	}

	if s.rad == nil {
		d.Message = "Radarr is not configured yet. Go to Settings."
		if err := s.executeTemplate(w, "movies.tmpl", d); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	// TODO: replace with real call once the Radarr client exposes it.
	// For now, render an empty list with a friendly message so the build succeeds.
	d.Message = "Connected to Radarr. (Movie listing not implemented yet.)"

	if err := s.executeTemplate(w, "movies.tmpl", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Settings (GET/POST) --

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	type data struct {
		Title     string
		RadarrURL string
		RadarrKey string
	}
	d := data{
		Title:     "Settings",
		RadarrURL: s.cfg.RadarrURL,
		RadarrKey: s.cfg.RadarrKey,
	}
	if err := s.executeTemplate(w, "settings.tmpl", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	url := r.FormValue("radarr_url")
	key := r.FormValue("radarr_apikey")

	// Update in-memory config
	s.cfg.RadarrURL = url
	s.cfg.RadarrKey = key

	// Persist to disk
	if err := s.cfg.Save(); err != nil {
		http.Error(w, "failed to save config: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Rebuild Radarr client
	s.rebuildRadarr()

	// Redirect back to settings so the form shows saved values.
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

// -- helpers --

func (s *Server) executeTemplate(w http.ResponseWriter, name string, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return s.tpl.ExecuteTemplate(w, name, data)
}

// If you need to embed a base layout, make sure your *.tmpl files use:
//   {{define "content"}} ... {{end}}
// and that layout.tmpl calls {{template "content" .}}.
// All templates are parsed together in server.go (ParseGlob).
var _ = template.HTML // keep html/template imported even if not referenced elsewhere
