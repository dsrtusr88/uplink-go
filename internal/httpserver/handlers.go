package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
	type pagination struct {
		Total      int
		Limit      int
		Offset     int
		Page       int
		PageSize   int
		TotalPages int
		HasMore    bool
		HasPrev    bool
		StartIndex int
		EndIndex   int
		PrevPage   int
		NextPage   int
		PrevOffset int
		NextOffset int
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
		Total              int
		HasMore            bool
		Pagination         pagination
		PreservedQuery     map[string][]string
	}

	d := data{Title: "Library"}

	const defaultPageSize = 10

	query := r.URL.Query()
	limit := parsePositiveInt(query.Get("limit"))
	pageSize := parsePositiveInt(query.Get("pageSize"))
	pageParam := parsePositiveInt(query.Get("page"))
	offset := parseNonNegativeInt(query.Get("offset"))

	if pageParam > 0 {
		if pageSize > 0 {
			limit = pageSize
		} else if limit <= 0 {
			limit = defaultPageSize
		}
		offset = (pageParam - 1) * limit
	}

	if limit <= 0 {
		if pageSize > 0 {
			limit = pageSize
		} else {
			limit = defaultPageSize
		}
	}

	preserved := make(map[string][]string)
	for key, values := range query {
		switch strings.ToLower(key) {
		case "limit", "offset", "page", "pagesize":
			continue
		}
		preserved[key] = append([]string(nil), values...)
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

	sort.Slice(allRows, func(i, j int) bool {
		if allRows[i].Adult != allRows[j].Adult {
			return allRows[i].Adult
		}
		if allRows[i].Pending != allRows[j].Pending {
			return allRows[i].Pending
		}
		return allRows[i].Title < allRows[j].Title
	})

	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}

	end := offset + limit
	if end > total {
		end = total
	}

	pageSizeOut := limit
	if pageSizeOut <= 0 {
		pageSizeOut = defaultPageSize
	}

	d.Movies = append([]movieRow(nil), allRows[offset:end]...)

	currentPage := pageParam
	if currentPage <= 0 && pageSizeOut > 0 {
		currentPage = 1
		if pageSizeOut > 0 {
			currentPage = (offset / pageSizeOut) + 1
		}
	}

	d.Total = total
	d.HasMore = end < total
	d.PreservedQuery = preserved

	pag := pagination{
		Total:      total,
		Limit:      limit,
		Offset:     offset,
		Page:       currentPage,
		PageSize:   pageSizeOut,
		HasMore:    d.HasMore,
		HasPrev:    offset > 0,
		StartIndex: 0,
		EndIndex:   0,
		PrevPage:   0,
		NextPage:   0,
		PrevOffset: 0,
		NextOffset: 0,
	}

	if total > 0 {
		if len(d.Movies) > 0 {
			pag.StartIndex = offset + 1
			if end > 0 {
				pag.EndIndex = end
			}
		} else {
			pag.StartIndex = total
			pag.EndIndex = total
		}
	}
	if pag.HasPrev {
		pag.PrevOffset = offset - pageSizeOut
		if pag.PrevOffset < 0 {
			pag.PrevOffset = 0
		}
		if pageSizeOut > 0 {
			pag.PrevPage = currentPage - 1
			if pag.PrevPage < 1 {
				pag.PrevPage = 1
			}
		}
	}
	if pag.HasMore {
		pag.NextOffset = offset + pageSizeOut
		if pageSizeOut > 0 {
			pag.NextPage = currentPage + 1
		}
	}

	if pageSizeOut > 0 && total > 0 {
		pag.TotalPages = ((total - 1) / pageSizeOut) + 1
	}

	d.Pagination = pag

	if len(allRows) == 0 {
		d.Message = "Radarr returned an empty library."
	} else if d.AdultCount == 0 && analyzer != nil && completeCount == total {
		d.Message = "No adult content detected in your library."
	}

	resp := struct {
		Progress           progressState `json:"progress"`
		QueueDepth         int           `json:"queueDepth"`
		AdultCount         int           `json:"adultCount"`
		MetadataConfigured bool          `json:"metadataConfigured"`
		Message            string        `json:"message,omitempty"`
		Error              string        `json:"error,omitempty"`
		Movies             []movieRow    `json:"movies"`
		Page               int           `json:"page"`
		PerPage            int           `json:"perPage"`
		TotalPages         int           `json:"totalPages"`
		Total              int           `json:"total"`
		RadarrAvailable    bool          `json:"radarrAvailable"`
	}{
		Progress:           collection.Progress,
		QueueDepth:         collection.QueueDepth,
		AdultCount:         collection.AdultCount,
		MetadataConfigured: collection.MetadataConfigured,
		Message:            collection.Message,
		Movies:             rows,
		Page:               currentPage,
		PerPage:            perPage,
		TotalPages:         totalPages,
		Total:              len(collection.Rows),
		RadarrAvailable:    collection.RadarrAvailable,
		Error:              apiErr,
	}

func parsePositiveInt(raw string) int {
	v := parseNonNegativeInt(raw)
	if v <= 0 {
		return 0
	}
	return v
}

func parseNonNegativeInt(raw string) int {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0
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
