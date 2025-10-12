package httpserver

import (
	"context"
	"html/template"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
)

type flash struct {
	Kind    string
	Message string
}

// -- Dashboard --

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ok, msg := s.testRadarr(r.Context())
	d := struct {
		Title              string
		RadarrConnected    bool
		RadarrMessage      string
		MetadataConfigured bool
		Flash              *flash
	}{
		Title:              "Dashboard",
		RadarrConnected:    ok,
		RadarrMessage:      msg,
		MetadataConfigured: s.analyzer() != nil,
	}

	if err := s.executeTemplate(w, "dashboard.content", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Movies --

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	type movieRow struct {
		Title    string
		Year     int
		TmdbID   int
		ImdbID   string
		Genres   []string
		HasFile  bool
		Adult    bool
		Source   string
		Reason   string
		Warnings []string
	}
	type data struct {
		Title              string
		Movies             []movieRow
		Message            string
		AdultCount         int
		MetadataConfigured bool
		Flash              *flash
	}

	d := data{Title: "Library"}

	client := s.radarrClient()
	if client == nil {
		d.Message = "Radarr is not configured yet. Update settings to connect."
		if err := s.executeTemplate(w, "movies.content", d); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	movies, err := client.Movies(ctx)
	if err != nil {
		d.Message = "Failed to load movies from Radarr: " + err.Error()
		if err := s.executeTemplate(w, "movies.content", d); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	analyzer := s.analyzer()
	d.MetadataConfigured = analyzer != nil

	for _, m := range movies {
		row := movieRow{
			Title:   m.Title,
			Year:    m.Year,
			TmdbID:  m.TmdbID,
			ImdbID:  m.ImdbID,
			Genres:  append([]string(nil), m.Genres...),
			HasFile: m.HasFile,
		}

		if analyzer != nil {
			lookupCtx, cancelLookup := context.WithTimeout(ctx, 6*time.Second)
			result := analyzer.Analyze(lookupCtx, analyze.Movie{
				Title:  m.Title,
				Year:   m.Year,
				TmdbID: m.TmdbID,
				ImdbID: strings.TrimSpace(m.ImdbID),
			})
			cancelLookup()
			row.Adult = result.Adult
			row.Source = result.Source
			row.Reason = result.Reason
			row.Warnings = append(row.Warnings, result.Warnings...)
			if row.Adult {
				d.AdultCount++
			}
		} else {
			row.Warnings = append(row.Warnings, "Metadata lookups are disabled. Provide TMDB and/or OMDb API keys in Settings.")
		}

		d.Movies = append(d.Movies, row)
	}

	sort.Slice(d.Movies, func(i, j int) bool {
		if d.Movies[i].Adult != d.Movies[j].Adult {
			return d.Movies[i].Adult
		}
		return d.Movies[i].Title < d.Movies[j].Title
	})

	if len(d.Movies) == 0 {
		d.Message = "Radarr returned an empty library."
	} else if d.AdultCount == 0 && analyzer != nil {
		d.Message = "No adult content detected in your library."
	}

	if err := s.executeTemplate(w, "movies.content", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Settings (GET/POST) --

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.configCopy()
	d := struct {
		Title     string
		RadarrURL string
		RadarrKey string
		TMDBKey   string
		OMDBKey   string
		Flash     *flash
	}{
		Title:     "Settings",
		RadarrURL: cfg.RadarrURL,
		RadarrKey: cfg.RadarrKey,
		TMDBKey:   cfg.TMDBKey,
		OMDBKey:   cfg.OMDBKey,
	}

	if err := s.executeTemplate(w, "settings.content", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "unable to parse form", http.StatusBadRequest)
		return
	}

	radarrURL := strings.TrimSpace(r.FormValue("radarr_url"))
	radarrKey := strings.TrimSpace(r.FormValue("radarr_apikey"))
	tmdbKey := strings.TrimSpace(r.FormValue("tmdb_apikey"))
	omdbKey := strings.TrimSpace(r.FormValue("omdb_apikey"))

	if err := s.updateConfig(func(cfg *config.Config) {
		cfg.RadarrURL = radarrURL
		cfg.RadarrKey = radarrKey
		cfg.TMDBKey = tmdbKey
		cfg.OMDBKey = omdbKey
	}); err != nil {
		http.Error(w, "failed to save config: "+err.Error(), http.StatusInternalServerError)
		return
	}

	ok, msg := s.testRadarr(r.Context())

	flashType := "success"
	if !ok {
		flashType = "warning"
		if radarrURL != "" && radarrKey != "" {
			flashType = "error"
		}
	}

	d := struct {
		Title     string
		RadarrURL string
		RadarrKey string
		TMDBKey   string
		OMDBKey   string
		Flash     *flash
	}{
		Title:     "Settings",
		RadarrURL: radarrURL,
		RadarrKey: radarrKey,
		TMDBKey:   tmdbKey,
		OMDBKey:   omdbKey,
		Flash: &flash{
			Kind:    flashType,
			Message: "Settings saved. " + msg,
		},
	}

	if err := s.executeTemplate(w, "settings.content", d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// -- helpers --

func (s *Server) executeTemplate(w http.ResponseWriter, content string, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var body strings.Builder
	if err := s.templates.ExecuteTemplate(&body, content, data); err != nil {
		return err
	}
	layoutData := struct {
		Title string
		Flash *flash
		Body  template.HTML
	}{
		Title: extractTitle(data),
		Flash: extractFlash(data),
		Body:  template.HTML(body.String()),
	}
	return s.templates.ExecuteTemplate(w, "layout.tmpl", layoutData)
}

func extractTitle(data any) string {
	rv := reflect.ValueOf(data)
	if !rv.IsValid() {
		return ""
	}
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return ""
	}
	field := rv.FieldByName("Title")
	if field.IsValid() && field.Kind() == reflect.String {
		return field.String()
	}
	return ""
}

func extractFlash(data any) *flash {
	rv := reflect.ValueOf(data)
	if !rv.IsValid() {
		return nil
	}
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}
	field := rv.FieldByName("Flash")
	if !field.IsValid() {
		return nil
	}
	if field.Kind() == reflect.Pointer && !field.IsNil() {
		if f, ok := field.Interface().(*flash); ok {
			return f
		}
	}
	return nil
}
