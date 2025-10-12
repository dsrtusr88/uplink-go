package httpserver

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

type flash struct {
	Kind    string
	Message string
}

type page struct {
	Title    string
	Template string
	Flash    *flash
	Data     any
}

type progressState struct {
	Total    int
	Complete int
	Pending  int
}

func (s *Server) render(w http.ResponseWriter, p page) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return s.templates.Render(w, p)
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

	if err := s.render(w, page{Title: d.Title, Template: "dashboard.content", Flash: d.Flash, Data: d}); err != nil {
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
		Pending  bool
	}
	type data struct {
		Title              string
		Movies             []movieRow
		Message            string
		AdultCount         int
		MetadataConfigured bool
		Flash              *flash
		Progress           progressState
		QueueDepth         int
	}

	d := data{Title: "Library"}

	client := s.radarrClient()
	if client == nil {
		d.Message = "Radarr is not configured yet. Update settings to connect."
		if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	movies, err := client.Movies(ctx)
	if err != nil {
		d.Message = "Failed to load movies from Radarr: " + err.Error()
		if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	analyzer := s.analyzer()
	d.MetadataConfigured = analyzer != nil

	ids := make([]int, 0, len(movies))
	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	entryMap, _ := s.analysis.Snapshot(ids)

	completeCount := 0
	pendingCount := 0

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
			entry, ok := entryMap[m.ID]
			if !ok {
				entry = s.analysis.Enqueue(m.ID, toAnalyzeMovie(m))
				entryMap[m.ID] = entry
			}

			if entry.Pending && !entry.Complete {
				row.Pending = true
				pendingCount++
				row.Warnings = append(row.Warnings, "Metadata analysis queued…")
			} else if entry.Complete {
				completeCount++
				row.Adult = entry.Result.Adult
				row.Source = entry.Result.Source
				row.Reason = entry.Result.Reason
				row.Warnings = append(row.Warnings, entry.Result.Warnings...)
				if row.Adult {
					d.AdultCount++
				}
			} else {
				row.Pending = true
				pendingCount++
				row.Warnings = append(row.Warnings, "Metadata analysis queued…")
			}
		} else {
			row.Warnings = append(row.Warnings, "Metadata lookups are disabled. Provide TMDB and/or OMDb API keys in Settings.")
		}

		d.Movies = append(d.Movies, row)
	}

	d.Progress = progressState{
		Total:    len(movies),
		Complete: completeCount,
		Pending:  pendingCount,
	}
	d.QueueDepth = s.analysis.QueueDepth()

	sort.Slice(d.Movies, func(i, j int) bool {
		if d.Movies[i].Adult != d.Movies[j].Adult {
			return d.Movies[i].Adult
		}
		if d.Movies[i].Pending != d.Movies[j].Pending {
			return d.Movies[i].Pending
		}
		return d.Movies[i].Title < d.Movies[j].Title
	})

	if len(d.Movies) == 0 {
		d.Message = "Radarr returned an empty library."
	} else if d.AdultCount == 0 && analyzer != nil {
		d.Message = "No adult content detected in your library."
	}

	if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func buildAnalyzeMovie(m radarr.Movie) analyze.Movie {
	return analyze.Movie{
		Title:  strings.TrimSpace(m.Title),
		Year:   m.Year,
		TmdbID: m.TmdbID,
		ImdbID: strings.TrimSpace(m.ImdbID),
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
		IMDbKey   string
		Flash     *flash
	}{
		Title:     "Settings",
		RadarrURL: cfg.RadarrURL,
		RadarrKey: cfg.RadarrKey,
		TMDBKey:   cfg.TMDBKey,
		OMDBKey:   cfg.OMDBKey,
		IMDbKey:   cfg.IMDbKey,
	}

	if err := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d}); err != nil {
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
	imdbKey := strings.TrimSpace(r.FormValue("imdb_apikey"))

	if err := s.updateConfig(func(cfg *config.Config) {
		cfg.RadarrURL = radarrURL
		cfg.RadarrKey = radarrKey
		cfg.TMDBKey = tmdbKey
		cfg.OMDBKey = omdbKey
		cfg.IMDbKey = imdbKey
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
		IMDbKey   string
		Flash     *flash
	}{
		Title:     "Settings",
		RadarrURL: radarrURL,
		RadarrKey: radarrKey,
		TMDBKey:   tmdbKey,
		OMDBKey:   omdbKey,
		IMDbKey:   imdbKey,
		Flash: &flash{
			Kind:    flashType,
			Message: "Settings saved. " + msg,
		},
	}

	if err := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func toAnalyzeMovie(movie radarr.Movie) analyze.Movie {
	return analyze.Movie{
		Title:  strings.TrimSpace(movie.Title),
		Year:   movie.Year,
		TmdbID: movie.TmdbID,
		ImdbID: strings.TrimSpace(movie.ImdbID),
	}
}
