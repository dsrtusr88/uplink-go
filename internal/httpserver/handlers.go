package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	Subnav   []subnavItem
}

type subnavItem struct {
	Label  string
	Href   string
	Active bool
}

type progressState struct {
	Total      int     `json:"total"`
	Complete   int     `json:"complete"`
	Pending    int     `json:"pending"`
	Scheduled  int     `json:"scheduled"`
	Percent    float64 `json:"percent"`
	NextRetry  string  `json:"nextRetry,omitempty"`
	ETASeconds int     `json:"etaSeconds,omitempty"`
	ETA        string  `json:"eta,omitempty"`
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
	RangeStart         int
	RangeEnd           int
	HasNext            bool
	HasPrev            bool
	NextPage           int
	PrevPage           int
	PreservedParams    []queryParam
	PerPageParam       string
	ActiveSort         string
	SortLinks          map[string]string
	StatusFilter       string
	SyncPaused         bool
}

type workStatusPageData struct {
	Title              string
	Message            string
	AdultCount         int
	MetadataConfigured bool
	Progress           progressState
	QueueDepth         int
	SyncPaused         bool
	TrackerReadiness   []trackerStatus
	Flash              *flash
}

type moviesStatusResponse struct {
	Progress           progressState     `json:"progress"`
	QueueDepth         int               `json:"queueDepth"`
	AdultCount         int               `json:"adultCount"`
	MetadataConfigured bool              `json:"metadataConfigured"`
	Message            string            `json:"message,omitempty"`
	Error              string            `json:"error,omitempty"`
	Movies             []movieRow        `json:"movies"`
	Page               int               `json:"page"`
	PerPage            int               `json:"perPage"`
	TotalPages         int               `json:"totalPages"`
	Total              int               `json:"total"`
	RadarrAvailable    bool              `json:"radarrAvailable"`
	TrackerReadiness   []trackerStatus   `json:"trackerReadiness"`
	RangeStart         int               `json:"rangeStart"`
	RangeEnd           int               `json:"rangeEnd"`
	HasNext            bool              `json:"hasNext"`
	HasPrev            bool              `json:"hasPrev"`
	NextPage           int               `json:"nextPage"`
	PrevPage           int               `json:"prevPage"`
	PerPageParam       string            `json:"perPageParam"`
	ActiveSort         string            `json:"activeSort"`
	SortLinks          map[string]string `json:"sortLinks"`
	StatusFilter       string            `json:"statusFilter"`
	SyncPaused         bool              `json:"syncPaused"`
}

type queryParam struct {
	Key   string
	Value string
}

type uploadAssistantTypeOption struct {
	Value config.UploadAssistantValueType
	Label string
}

type uploadAssistantEntryView struct {
	Index      int
	Section    string
	Subsection string
	Key        string
	Type       config.UploadAssistantValueType
	Value      string
	ListValue  string
}

type settingsPageData struct {
	Title                   string
	RadarrURL               string
	RadarrKey               string
	TMDBKey                 string
	OMDBKey                 string
	IMDbKey                 string
	MediaInfoPath           string
	MediaRoot               string
	IncludeMonitored        bool
	IncludeMissing          bool
	IncludeExisting         bool
	IncludeUnmonitored      bool
	UploadAssistantEnabled  bool
	UploadAssistantPython   string
	UploadAssistantWorkDir  string
	UploadAssistantEntries  []uploadAssistantEntryView
	UploadAssistantTypes    []uploadAssistantTypeOption
	UploadAssistantNextIdx  int
	UploadAssistantUserArgs string
	UploadAssistantBuilder  []uploadAssistantBuilderSection
	Flash                   *flash
	ActiveSection           string
}

const (
	settingsSectionRadarr          = "radarr"
	settingsSectionUploadAssistant = "upload-assistant"
	settingsSectionConfigBuilder   = "config-builder"
	settingsSectionUserArgs        = "user-args"
)

func normalizeSettingsSection(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case settingsSectionUploadAssistant, "uploadassistant", "upload_assistant":
		return settingsSectionUploadAssistant
	case settingsSectionConfigBuilder, "configbuilder", "config_builder":
		return settingsSectionConfigBuilder
	case settingsSectionUserArgs, "userargs", "user_args":
		return settingsSectionUserArgs
	case settingsSectionRadarr:
		return settingsSectionRadarr
	default:
		return settingsSectionRadarr
	}
}

func settingsSubnav(active string) []subnavItem {
	activeSection := normalizeSettingsSection(active)
	sections := []struct {
		label   string
		section string
	}{
		{label: "Radarr Configuration", section: settingsSectionRadarr},
		{label: "Upload Assistant", section: settingsSectionUploadAssistant},
		{label: "Config Builder", section: settingsSectionConfigBuilder},
		{label: "user_args.json", section: settingsSectionUserArgs},
	}

	items := make([]subnavItem, 0, len(sections))
	for _, entry := range sections {
		items = append(items, subnavItem{
			Label:  entry.label,
			Href:   "/settings?section=" + entry.section,
			Active: entry.section == activeSection,
		})
	}
	return items
}

func newSettingsPageData(cfg config.Config, entries []config.UploadAssistantEntry, active string, flash *flash) settingsPageData {
	entryViews := makeUploadAssistantEntryViews(entries)
	nextIdx := len(entryViews)
	return settingsPageData{
		Title:                   "Settings",
		RadarrURL:               cfg.RadarrURL,
		RadarrKey:               cfg.RadarrKey,
		TMDBKey:                 cfg.TMDBKey,
		OMDBKey:                 cfg.OMDBKey,
		IMDbKey:                 cfg.IMDbKey,
		MediaInfoPath:           cfg.MediaInfoPath,
		MediaRoot:               cfg.MediaRoot,
		IncludeMonitored:        cfg.IncludeMonitored,
		IncludeMissing:          cfg.IncludeMissing,
		IncludeExisting:         cfg.IncludeExisting,
		IncludeUnmonitored:      cfg.IncludeUnmonitored,
		UploadAssistantEnabled:  cfg.UploadAssistantEnabled,
		UploadAssistantPython:   cfg.UploadAssistantPython,
		UploadAssistantWorkDir:  cfg.UploadAssistantWorkDir,
		UploadAssistantEntries:  entryViews,
		UploadAssistantTypes:    uploadAssistantTypeOptions(),
		UploadAssistantNextIdx:  nextIdx,
		UploadAssistantUserArgs: cfg.UploadAssistantUserArgs,
		UploadAssistantBuilder:  uploadAssistantBuilderSections,
		Flash:                   flash,
		ActiveSection:           normalizeSettingsSection(active),
	}
}

func makeUploadAssistantEntryViews(entries []config.UploadAssistantEntry) []uploadAssistantEntryView {
	if len(entries) == 0 {
		return []uploadAssistantEntryView{{
			Index: 0,
			Type:  config.UploadAssistantValueString,
		}}
	}
	views := make([]uploadAssistantEntryView, 0, len(entries))
	for idx, entry := range entries {
		listValue := ""
		if len(entry.Values) > 0 {
			listValue = strings.Join(entry.Values, "\n")
		}
		entryType := entry.Type
		if !entryType.Valid() {
			entryType = config.UploadAssistantValueString
		}
		views = append(views, uploadAssistantEntryView{
			Index:      idx,
			Section:    entry.Section,
			Subsection: entry.Subsection,
			Key:        entry.Key,
			Type:       entryType,
			Value:      entry.Value,
			ListValue:  listValue,
		})
	}
	return views
}

func uploadAssistantTypeOptions() []uploadAssistantTypeOption {
	types := config.UploadAssistantValueTypes()
	options := make([]uploadAssistantTypeOption, 0, len(types))
	for _, t := range types {
		options = append(options, uploadAssistantTypeOption{Value: t, Label: t.Label()})
	}
	return options
}

func parseUploadAssistantEntries(form url.Values) ([]config.UploadAssistantEntry, error) {
	const (
		prefix        = "ua_entry_"
		sectionSuffix = "_section"
	)
	indexes := make([]int, 0)
	seen := make(map[int]struct{})
	for key := range form {
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, sectionSuffix) {
			continue
		}
		trimmed := strings.TrimSuffix(strings.TrimPrefix(key, prefix), sectionSuffix)
		idx, err := strconv.Atoi(trimmed)
		if err != nil {
			continue
		}
		if _, ok := seen[idx]; ok {
			continue
		}
		seen[idx] = struct{}{}
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)

	entries := make([]config.UploadAssistantEntry, 0, len(indexes))
	for _, idx := range indexes {
		base := fmt.Sprintf("ua_entry_%d_", idx)
		section := strings.TrimSpace(form.Get(base + "section"))
		subsection := strings.TrimSpace(form.Get(base + "subsection"))
		key := strings.TrimSpace(form.Get(base + "key"))
		typeRaw := strings.TrimSpace(form.Get(base + "type"))
		value := strings.TrimSpace(form.Get(base + "value"))
		listRaw := form.Get(base + "list")

		if section == "" && subsection == "" && key == "" && typeRaw == "" && value == "" && strings.TrimSpace(listRaw) == "" {
			continue
		}

		entryType := config.UploadAssistantValueType(typeRaw)
		if typeRaw == "" {
			entryType = config.UploadAssistantValueString
		}
		if !entryType.Valid() {
			return nil, fmt.Errorf("unknown Upload Assistant value type %q", typeRaw)
		}

		entry := config.UploadAssistantEntry{
			Section:    section,
			Subsection: subsection,
			Key:        key,
			Type:       entryType,
		}

		switch entryType {
		case config.UploadAssistantValueList:
			normalized := strings.ReplaceAll(listRaw, "\r\n", "\n")
			normalized = strings.ReplaceAll(normalized, "\r", "\n")
			normalized = strings.TrimRight(normalized, "\n")
			if normalized == "" {
				entry.Values = []string{}
			} else {
				entry.Values = strings.Split(normalized, "\n")
			}
		case config.UploadAssistantValueNone:
			entry.Value = ""
		default:
			entry.Value = value
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

func (s *Server) render(w http.ResponseWriter, p page) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return s.templates.Render(w, p)
}

// -- Dashboard --

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ok, msg := s.testRadarr(r.Context(), false)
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
	sortKey := normalizeSortKey(q.Get("sort"))
	statusFilter := normalizeStatusFilter(q.Get("status"))
	perPageParam := "per_page"
	perPageRaw := q.Get("per_page")
	if perPageRaw == "" {
		perPageRaw = q.Get("pageSize")
		if perPageRaw != "" {
			perPageParam = "pageSize"
		}
	}
	perPage := clampPerPage(parsePositiveInt(perPageRaw, defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	filteredRows := filterMovieRows(collection.Rows, statusFilter)
	sortedRows := sortMovieRows(filteredRows, sortKey)
	rows, currentPage, totalPages := paginateMovies(sortedRows, pageNum, perPage)
	total := len(sortedRows)
	rangeStart, rangeEnd := paginationRange(currentPage, perPage, len(rows), total)
	hasPrev := totalPages > 0 && currentPage > 1
	hasNext := totalPages > 0 && currentPage < totalPages
	prevPage := currentPage
	nextPage := currentPage
	if hasPrev {
		prevPage = currentPage - 1
	}
	if hasNext {
		nextPage = currentPage + 1
	}
	preserved := preservedQueryParams(q)
	sortLinks := buildSortLinks(q, perPageParam, perPage)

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
		Total:              total,
		RangeStart:         rangeStart,
		RangeEnd:           rangeEnd,
		HasNext:            hasNext,
		HasPrev:            hasPrev,
		NextPage:           nextPage,
		PrevPage:           prevPage,
		PreservedParams:    preserved,
		PerPageParam:       perPageParam,
		ActiveSort:         sortKey,
		SortLinks:          sortLinks,
		StatusFilter:       statusFilter,
		SyncPaused:         s.isLibrarySyncPaused(),
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleWorkStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)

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

	d := workStatusPageData{
		Title:              "Work Status",
		Message:            collection.Message,
		AdultCount:         collection.AdultCount,
		MetadataConfigured: collection.MetadataConfigured,
		Progress:           collection.Progress,
		QueueDepth:         collection.QueueDepth,
		SyncPaused:         s.isLibrarySyncPaused(),
		TrackerReadiness:   collection.TrackerReadiness,
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "workstatus.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleMoviesStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum := parsePositiveInt(q.Get("page"), 1)
	sortKey := normalizeSortKey(q.Get("sort"))
	statusFilter := normalizeStatusFilter(q.Get("status"))
	perPageParam := "per_page"
	perPageRaw := q.Get("per_page")
	if perPageRaw == "" {
		perPageRaw = q.Get("pageSize")
		if perPageRaw != "" {
			perPageParam = "pageSize"
		}
	}
	perPage := clampPerPage(parsePositiveInt(perPageRaw, defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	filteredRows := filterMovieRows(collection.Rows, statusFilter)
	sortedRows := sortMovieRows(filteredRows, sortKey)
	rows, currentPage, totalPages := paginateMovies(sortedRows, pageNum, perPage)
	total := len(sortedRows)
	rangeStart, rangeEnd := paginationRange(currentPage, perPage, len(rows), total)
	hasPrev := totalPages > 0 && currentPage > 1
	hasNext := totalPages > 0 && currentPage < totalPages
	prevPage := currentPage
	nextPage := currentPage
	if hasPrev {
		prevPage = currentPage - 1
	}
	if hasNext {
		nextPage = currentPage + 1
	}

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
		Total:              total,
		RadarrAvailable:    collection.RadarrAvailable,
		TrackerReadiness:   collection.TrackerReadiness,
		Error:              apiErr,
		RangeStart:         rangeStart,
		RangeEnd:           rangeEnd,
		HasNext:            hasNext,
		HasPrev:            hasPrev,
		NextPage:           nextPage,
		PrevPage:           prevPage,
		PerPageParam:       perPageParam,
		ActiveSort:         sortKey,
		SortLinks:          buildSortLinks(q, perPageParam, perPage),
		StatusFilter:       statusFilter,
		SyncPaused:         s.isLibrarySyncPaused(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	encodeErr := json.NewEncoder(w).Encode(resp)
	if encodeErr != nil {
		http.Error(w, encodeErr.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleMoviesStream(w http.ResponseWriter, r *http.Request) {
	if s.analysis == nil {
		http.Error(w, "analysis unavailable", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	updates := s.analysis.Subscribe()
	defer s.analysis.Unsubscribe(updates)

	ctx := r.Context()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	_, _ = fmt.Fprintf(w, ": connected\n\n")
	_, _ = fmt.Fprintf(w, "event: refresh\ndata: {}\n\n")
	flusher.Flush()

	for {
		select {
		case <-ctx.Done():
			return
		case <-updates:
			_, _ = fmt.Fprintf(w, "event: refresh\ndata: {}\n\n")
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleMoviesSyncTrigger(w http.ResponseWriter, r *http.Request) {
	go s.queueLibraryWork(context.Background(), true)
	if s.analysis != nil {
		s.analysis.Notify()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "queued"})
}

func (s *Server) handleMoviesSyncPause(w http.ResponseWriter, r *http.Request) {
	s.setLibrarySyncPaused(true)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"paused": true})
}

func (s *Server) handleMoviesSyncResume(w http.ResponseWriter, r *http.Request) {
	s.setLibrarySyncPaused(false)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"paused": false})
}

func (s *Server) handleMovieAnalyze(w http.ResponseWriter, r *http.Request) {
	if s.analysis == nil {
		http.Error(w, "analysis unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.analyzer() == nil {
		http.Error(w, "metadata analysis is disabled", http.StatusConflict)
		return
	}

	id := parsePositiveInt(r.URL.Query().Get("id"), 0)
	if id <= 0 {
		http.Error(w, "movie id is required", http.StatusBadRequest)
		return
	}

	radarrMovie, ok := s.cachedRadarrMovie(id)
	if !ok {
		client := s.radarrClient()
		if client == nil {
			http.Error(w, "radarr is not configured", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		movie, err := client.Movie(ctx, id)
		if err != nil {
			http.Error(w, "failed to load movie from radarr", http.StatusBadGateway)
			return
		}
		radarrMovie = cloneRadarrMovie(*movie)
	}

	fingerprint := analysisFingerprint(radarrMovie)
	entry := s.analysis.ForceEnqueue(radarrMovie.ID, toAnalyzeMovie(radarrMovie), fingerprint)
	if s.analysis != nil {
		s.analysis.Notify()
	}

	queued := entry.Pending
	scheduled := !queued && !entry.Complete && !entry.RetryAt.IsZero()
	resp := map[string]any{
		"id":        radarrMovie.ID,
		"queued":    queued,
		"scheduled": scheduled,
		"attempts":  entry.Attempts,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(resp)
}

func paginationRange(page, perPage, pageCount, total int) (int, int) {
	if total == 0 || pageCount == 0 {
		return 0, 0
	}
	if perPage <= 0 {
		perPage = defaultMoviesPerPage
	}
	if page < 1 {
		page = 1
	}
	start := (page-1)*perPage + 1
	if start > total {
		start = total
	}
	end := start + pageCount - 1
	if end > total {
		end = total
	}
	return start, end
}

func normalizeSortKey(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "title", "year", "status":
		return key
	default:
		return "status"
	}
}

func normalizeStatusFilter(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "queued", "scheduled", "adult", "clean":
		return key
	default:
		return ""
	}
}

func buildSortLinks(q url.Values, perPageParam string, perPage int) map[string]string {
	keys := []string{"title", "year", "status"}
	links := make(map[string]string, len(keys))
	for _, key := range keys {
		params := cloneValues(q)
		params.Del("page")
		params.Del("per_page")
		params.Del("pageSize")
		params.Set("sort", key)
		if perPageParam != "" && perPage > 0 {
			params.Set(perPageParam, strconv.Itoa(perPage))
		}
		url := "/movies"
		if encoded := params.Encode(); encoded != "" {
			url += "?" + encoded
		}
		links[key] = url
	}
	return links
}

func cloneValues(q url.Values) url.Values {
	cloned := url.Values{}
	for key, values := range q {
		for _, value := range values {
			cloned.Add(key, value)
		}
	}
	return cloned
}

func preservedQueryParams(q url.Values) []queryParam {
	if len(q) == 0 {
		return nil
	}
	skip := map[string]struct{}{
		"page":     {},
		"per_page": {},
		"pageSize": {},
	}
	keys := make([]string, 0, len(q))
	for key := range q {
		if _, omit := skip[key]; omit {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	params := make([]queryParam, 0)
	for _, key := range keys {
		values := q[key]
		for _, value := range values {
			params = append(params, queryParam{Key: key, Value: value})
		}
	}
	return params
}

// -- Settings (GET/POST) --

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	section := normalizeSettingsSection(r.URL.Query().Get("section"))
	cfg := s.configCopy()
	d := newSettingsPageData(cfg, cfg.UploadAssistantEntries, section, nil)

	renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "unable to parse form", http.StatusBadRequest)
		return
	}

	section := normalizeSettingsSection(r.FormValue("section"))
	cfg := s.configCopy()

	switch section {
	case settingsSectionRadarr:
		radarrURL := strings.TrimSpace(r.FormValue("radarr_url"))
		radarrKey := strings.TrimSpace(r.FormValue("radarr_apikey"))
		tmdbKey := strings.TrimSpace(r.FormValue("tmdb_apikey"))
		omdbKey := strings.TrimSpace(r.FormValue("omdb_apikey"))
		imdbKey := strings.TrimSpace(r.FormValue("imdb_apikey"))
		mediaInfoPath := strings.TrimSpace(r.FormValue("mediainfo_path"))
		mediaRoot := strings.TrimSpace(r.FormValue("media_root"))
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
			cfg.MediaInfoPath = mediaInfoPath
			cfg.MediaRoot = strings.TrimSpace(mediaRoot)
			cfg.IncludeMonitored = includeMonitored
			cfg.IncludeUnmonitored = includeUnmonitored
			cfg.IncludeMissing = includeMissing
			cfg.IncludeExisting = includeExisting
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		ok, msg := s.testRadarr(r.Context(), true)

		flashType := "success"
		if !ok {
			flashType = "warning"
			if radarrURL != "" && radarrKey != "" {
				flashType = "error"
			}
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    flashType,
			Message: "Radarr settings saved. " + msg,
		})
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionUploadAssistant:
		uaEnabled := r.FormValue("ua_enabled") != ""
		uaPython := strings.TrimSpace(r.FormValue("ua_python"))
		uaWorkDir := strings.TrimSpace(r.FormValue("ua_workdir"))

		effectivePython := uaPython
		if effectivePython == "" {
			effectivePython = config.DefaultUploadAssistantPython
		}
		effectiveWorkDir := uaWorkDir
		if effectiveWorkDir == "" {
			effectiveWorkDir = config.DefaultUploadAssistantWorkDir
		}

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantEnabled = uaEnabled
			cfg.UploadAssistantPython = effectivePython
			cfg.UploadAssistantWorkDir = effectiveWorkDir
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "Upload Assistant settings saved.",
		})
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionConfigBuilder:
		uaEntries, entriesErr := parseUploadAssistantEntries(r.PostForm)
		if entriesErr != nil {
			d := newSettingsPageData(cfg, uaEntries, section, &flash{
				Kind:    "error",
				Message: "Invalid Upload Assistant entry: " + entriesErr.Error(),
			})
			renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
			if renderErr != nil {
				http.Error(w, renderErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		if _, buildErr := config.BuildUploadAssistantConfig(uaEntries); buildErr != nil {
			d := newSettingsPageData(cfg, uaEntries, section, &flash{
				Kind:    "error",
				Message: "Upload Assistant config is invalid: " + buildErr.Error(),
			})
			renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
			if renderErr != nil {
				http.Error(w, renderErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantEntries = uaEntries
			cfg.UploadAssistantConfig = ""
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "Upload Assistant config builder saved.",
		})
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionUserArgs:
		normalizeMultiline := func(raw string) string {
			if raw == "" {
				return ""
			}
			n := strings.ReplaceAll(raw, "\r\n", "\n")
			n = strings.TrimRight(n, "\n")
			return n
		}
		uaUserArgs := normalizeMultiline(r.FormValue("ua_user_args"))

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantUserArgs = uaUserArgs
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "user_args.json overrides saved.",
		})
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return
	}

	// Fallback to Radarr section if an unknown section was posted.
	http.Redirect(w, r, "/settings?section="+settingsSectionRadarr, http.StatusSeeOther)
}
