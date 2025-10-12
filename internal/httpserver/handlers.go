package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/config"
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
	Total     int     `json:"total"`
	Complete  int     `json:"complete"`
	Pending   int     `json:"pending"`
	Scheduled int     `json:"scheduled"`
	Percent   float64 `json:"percent"`
	NextRetry string  `json:"nextRetry,omitempty"`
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
	type filterOption struct {
		Value string
		Label string
	}
	type formValue struct {
		Name  string
		Value string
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
		StatusOptions      []filterOption
		ActiveStatus       string
		ActiveSort         string
		HiddenParams       []formValue
		SortLinks          map[string]string
	}

	d := data{Title: "Library"}

	cloneValues := func(values url.Values) url.Values {
		dup := make(url.Values, len(values))
		for k, vs := range values {
			dup[k] = append([]string(nil), vs...)
		}
		return dup
	}

	buildURL := func(values url.Values) string {
		encoded := values.Encode()
		if encoded == "" {
			return r.URL.Path
		}
		return r.URL.Path + "?" + encoded
	}

	normalizeStatus := func(value string) string {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "", "all":
			return ""
		case "pending", "scheduled", "adult", "clean":
			return strings.ToLower(strings.TrimSpace(value))
		default:
			return ""
		}
	}

	normalizeSort := func(value string) string {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "title", "year", "status":
			return strings.ToLower(strings.TrimSpace(value))
		default:
			return "status"
		}
	}

	rawQuery := r.URL.Query()
	statusFilter := normalizeStatus(rawQuery.Get("status"))
	sortKey := normalizeSort(rawQuery.Get("sort"))

	sanitizedQuery := cloneValues(rawQuery)
	if statusFilter == "" {
		sanitizedQuery.Del("status")
	} else {
		sanitizedQuery.Set("status", statusFilter)
	}
	sanitizedQuery.Set("sort", sortKey)

	d.ActiveStatus = statusFilter
	d.ActiveSort = sortKey

	d.HiddenParams = append(d.HiddenParams, formValue{Name: "sort", Value: sortKey})
	for key, values := range sanitizedQuery {
		if key == "status" || key == "sort" {
			continue
		}
		for _, v := range values {
			d.HiddenParams = append(d.HiddenParams, formValue{Name: key, Value: v})
		}
	}

	d.SortLinks = make(map[string]string, 3)
	for _, key := range []string{"status", "title", "year"} {
		values := cloneValues(sanitizedQuery)
		values.Set("sort", key)
		d.SortLinks[key] = buildURL(values)
	}

	d.StatusOptions = []filterOption{
		{Value: "", Label: "All"},
		{Value: "pending", Label: "Pending"},
		{Value: "scheduled", Label: "Scheduled"},
		{Value: "adult", Label: "Adult"},
		{Value: "clean", Label: "Clean"},
	}

	client := s.radarrClient()
	if client == nil {
		d.Message = "Radarr is not configured yet. Update settings to connect."
		d.PreservedQuery = preserved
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
		d.PreservedQuery = preserved
		if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

	entryMap, _ := s.analysis.Snapshot(ids)

	completeCount := 0
	pendingCount := 0
	scheduledCount := 0
	var nextRetry time.Time
	now := time.Now()
	queuedThisRequest := 0
	const maxImmediateQueue = 8

	allRows := make([]movieRow, 0, len(movies))

	for _, m := range movies {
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

		allRows = append(allRows, row)
	}

	total := len(allRows)

	d.Progress = progressState{
		Total:     total,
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

	originalCount := len(d.Movies)

	matchesStatus := func(row movieRow, filter string) bool {
		switch filter {
		case "pending":
			return row.Pending
		case "scheduled":
			return row.Scheduled
		case "adult":
			return row.Adult
		case "clean":
			return !row.Pending && !row.Scheduled && !row.Adult
		default:
			return true
		}
	}

	if statusFilter != "" {
		filtered := d.Movies[:0]
		for _, row := range d.Movies {
			if matchesStatus(row, statusFilter) {
				filtered = append(filtered, row)
			}
		}
		d.Movies = filtered
	}

	statusRank := func(row movieRow) int {
		switch {
		case row.Adult:
			return 0
		case row.Pending:
			return 1
		case row.Scheduled:
			return 2
		default:
			return 3
		}
	}

	sort.SliceStable(d.Movies, func(i, j int) bool {
		switch sortKey {
		case "title":
			if d.Movies[i].Title == d.Movies[j].Title {
				return d.Movies[i].Year < d.Movies[j].Year
			}
			return d.Movies[i].Title < d.Movies[j].Title
		case "year":
			if d.Movies[i].Year == d.Movies[j].Year {
				return d.Movies[i].Title < d.Movies[j].Title
			}
			if d.Movies[i].Year == 0 {
				return false
			}
			if d.Movies[j].Year == 0 {
				return true
			}
			return d.Movies[i].Year < d.Movies[j].Year
		default:
			rankI := statusRank(d.Movies[i])
			rankJ := statusRank(d.Movies[j])
			if rankI != rankJ {
				return rankI < rankJ
			}
			return d.Movies[i].Title < d.Movies[j].Title
		}
	})

	switch {
	case originalCount == 0:
		d.Message = "Radarr returned an empty library."
	case d.AdultCount == 0 && analyzer != nil && completeCount == originalCount:
		d.Message = "No adult content detected in your library."
	}

	if len(d.Movies) == 0 && originalCount > 0 {
		d.Message = "No movies match the current filters."
	}

	if err := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	return v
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
