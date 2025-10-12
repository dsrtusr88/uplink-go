package httpserver

import (
	"context"
	"fmt"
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
	Total     int
	Complete  int
	Pending   int
	Scheduled int
	Percent   float64
	NextRetry string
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
		Title      string
		Year       int
		TmdbID     int
		ImdbID     string
		Genres     []string
		HasFile    bool
		Adult      bool
		Source     string
		Reason     string
		Warnings   []string
		Pending    bool
		Scheduled  bool
		Attempts   int
		RetryETA   string
		LastCheck  string
		RadarrLink string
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
		RadarrBaseURL      string
		HiddenCount        int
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
	cfg := s.configCopy()
	d.RadarrBaseURL = strings.TrimRight(strings.TrimSpace(cfg.RadarrURL), "/")

	filteredMovies, hiddenCount := filterRadarrMovies(movies, cfg)
	d.HiddenCount = hiddenCount

	if len(filteredMovies) == 0 && d.Message == "" {
		if len(movies) == 0 {
			d.Message = "Radarr returned an empty library."
		} else if hiddenCount > 0 {
			d.Message = "No movies match the current filters."
		}
	}

	ids := make([]int, 0, len(filteredMovies))
	for _, m := range filteredMovies {
		ids = append(ids, m.ID)
	}

	entryMap, _ := s.analysis.Snapshot(ids)

	completeCount := 0
	pendingCount := 0
	scheduledCount := 0
	var nextRetry time.Time
	now := time.Now()
	queuedThisRequest := 0
	const maxImmediateQueue = 8

	for _, m := range filteredMovies {
		row := movieRow{
			Title:   m.Title,
			Year:    m.Year,
			TmdbID:  m.TmdbID,
			ImdbID:  m.ImdbID,
			Genres:  append([]string(nil), m.Genres...),
			HasFile: m.HasFile,
		}
		if d.RadarrBaseURL != "" {
			row.RadarrLink = fmt.Sprintf("%s/movie/%d", d.RadarrBaseURL, m.ID)
		}

		if analyzer != nil {
			entry, ok := entryMap[m.ID]
			if !ok {
				entry = s.analysis.EnsureEntry(m.ID)
				entryMap[m.ID] = entry
			}

			if !entry.Pending && !entry.Complete && queuedThisRequest < maxImmediateQueue {
				queued := s.analysis.Enqueue(m.ID, toAnalyzeMovie(m))
				if queued.Pending {
					entry = queued
					entryMap[m.ID] = entry
					queuedThisRequest++
				}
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
				if !entry.Updated.IsZero() {
					row.LastCheck = entry.Updated.Local().Format("Jan 2 15:04")
				}
				if entry.Attempts > 0 {
					row.Attempts = entry.Attempts
				}
			} else {
				row.Scheduled = true
				scheduledCount++
				if !entry.RetryAt.IsZero() {
					if entry.RetryAt.After(now) {
						row.RetryETA = entry.RetryAt.Local().Format("15:04")
						if nextRetry.IsZero() || entry.RetryAt.Before(nextRetry) {
							nextRetry = entry.RetryAt
						}
					}
				}
				row.Warnings = append(row.Warnings, "Awaiting background analysis…")
				if entry.Attempts > 0 {
					row.Attempts = entry.Attempts
				}
			}
		} else {
			row.Warnings = append(row.Warnings, "Metadata lookups are disabled. Provide TMDB and/or OMDb API keys in Settings.")
		}

		d.Movies = append(d.Movies, row)
	}

	d.Progress = progressState{
		Total:     len(filteredMovies),
		Complete:  completeCount,
		Pending:   pendingCount,
		Scheduled: scheduledCount,
	}
	if d.Progress.Total > 0 {
		d.Progress.Percent = (float64(d.Progress.Complete) / float64(d.Progress.Total)) * 100
	}
	if !nextRetry.IsZero() {
		d.Progress.NextRetry = nextRetry.Local().Format("15:04")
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
		if d.Message == "" {
			d.Message = "Radarr returned an empty library."
		}
	} else if d.AdultCount == 0 && analyzer != nil && completeCount == len(d.Movies) {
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
		Title              string
		RadarrURL          string
		RadarrKey          string
		TMDBKey            string
		OMDBKey            string
		IMDbKey            string
		IncludeMonitored   bool
		IncludeUnmonitored bool
		IncludeMissing     bool
		IncludeExisting    bool
		Flash              *flash
	}{
		Title:              "Settings",
		RadarrURL:          cfg.RadarrURL,
		RadarrKey:          cfg.RadarrKey,
		TMDBKey:            cfg.TMDBKey,
		OMDBKey:            cfg.OMDBKey,
		IMDbKey:            cfg.IMDbKey,
		IncludeMonitored:   cfg.IncludeMonitored,
		IncludeUnmonitored: cfg.IncludeUnmonitored,
		IncludeMissing:     cfg.IncludeMissing,
		IncludeExisting:    cfg.IncludeExisting,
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
	includeMonitored := r.FormValue("include_monitored") != ""
	includeUnmonitored := r.FormValue("include_unmonitored") != ""
	includeMissing := r.FormValue("include_missing") != ""
	includeExisting := r.FormValue("include_existing") != ""

	if err := s.updateConfig(func(cfg *config.Config) {
		cfg.RadarrURL = radarrURL
		cfg.RadarrKey = radarrKey
		cfg.TMDBKey = tmdbKey
		cfg.OMDBKey = omdbKey
		cfg.IMDbKey = imdbKey
		cfg.IncludeMonitored = includeMonitored
		cfg.IncludeUnmonitored = includeUnmonitored
		cfg.IncludeMissing = includeMissing
		cfg.IncludeExisting = includeExisting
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
		Title              string
		RadarrURL          string
		RadarrKey          string
		TMDBKey            string
		OMDBKey            string
		IMDbKey            string
		IncludeMonitored   bool
		IncludeUnmonitored bool
		IncludeMissing     bool
		IncludeExisting    bool
		Flash              *flash
	}{
		Title:              "Settings",
		RadarrURL:          radarrURL,
		RadarrKey:          radarrKey,
		TMDBKey:            tmdbKey,
		OMDBKey:            omdbKey,
		IMDbKey:            imdbKey,
		IncludeMonitored:   includeMonitored,
		IncludeUnmonitored: includeUnmonitored,
		IncludeMissing:     includeMissing,
		IncludeExisting:    includeExisting,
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
