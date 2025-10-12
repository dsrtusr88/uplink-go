package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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

type moviesPageData struct {
	Title              string
	Movies             []movieRow
	Message            string
	AdultCount         int
	MetadataConfigured bool
	Flash              *flash
	Progress           progressState
	QueueDepth         int
	RadarrBaseURL      string
	Page               int
	PerPage            int
	TotalPages         int
	Total              int
}

type moviesStatusResponse struct {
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
}

type settingsPageData struct {
	Title     string
	RadarrURL string
	RadarrKey string
	TMDBKey   string
	OMDBKey   string
	IMDbKey   string
	Flash     *flash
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

	renderErr := s.render(w, page{Title: d.Title, Template: "dashboard.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Movies --

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum := parsePositiveInt(q.Get("page"), 1)
	perPage := clampPerPage(parsePositiveInt(q.Get("per_page"), defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	rows, currentPage, totalPages := paginateMovies(collection.Rows, pageNum, perPage)

	statusCode := http.StatusOK
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		if collection.Message == "" {
			collection.Message = "Failed to load library status."
		}
	}

	d := moviesPageData{
		Title:              "Library",
		Movies:             rows,
		Message:            collection.Message,
		AdultCount:         collection.AdultCount,
		MetadataConfigured: collection.MetadataConfigured,
		Progress:           collection.Progress,
		QueueDepth:         collection.QueueDepth,
		RadarrBaseURL:      collection.RadarrBaseURL,
		Page:               currentPage,
		PerPage:            perPage,
		TotalPages:         totalPages,
		Total:              len(collection.Rows),
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}
}

	renderErr := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleMoviesStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum := parsePositiveInt(q.Get("page"), 1)
	perPage := clampPerPage(parsePositiveInt(q.Get("per_page"), defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	rows, currentPage, totalPages := paginateMovies(collection.Rows, pageNum, perPage)

	statusCode := http.StatusOK
	apiErr := ""
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		apiErr = collection.Message
		if apiErr == "" {
			apiErr = "Failed to load movie status"
		}
	}

	resp := moviesStatusResponse{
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

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	encodeErr := json.NewEncoder(w).Encode(resp)
	if encodeErr != nil {
		http.Error(w, encodeErr.Error(), http.StatusInternalServerError)
	}
}

// -- Settings (GET/POST) --

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.configCopy()
	d := settingsPageData{
		Title:     "Settings",
		RadarrURL: cfg.RadarrURL,
		RadarrKey: cfg.RadarrKey,
		TMDBKey:   cfg.TMDBKey,
		OMDBKey:   cfg.OMDBKey,
		IMDbKey:   cfg.IMDbKey,
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	parseErr := r.ParseForm()
	if parseErr != nil {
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

	saveErr := s.updateConfig(func(cfg *config.Config) {
		cfg.RadarrURL = radarrURL
		cfg.RadarrKey = radarrKey
		cfg.TMDBKey = tmdbKey
		cfg.OMDBKey = omdbKey
		cfg.IMDbKey = imdbKey
	})
	if saveErr != nil {
		http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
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

	d := settingsPageData{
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

	renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}
