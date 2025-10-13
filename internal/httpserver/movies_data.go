package httpserver

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

const (
	defaultMoviesPerPage       = 10
	maxMoviesPerPage           = 200
	radarrMoviesRequestTimeout = 60 * time.Second
	moviesCollectionCacheTTL   = 2 * time.Second
)

var errRadarrUnavailable = errors.New("radarr unavailable")

type movieRow struct {
	ID         int           `json:"id"`
	Title      string        `json:"title"`
	Year       int           `json:"year"`
	TmdbID     int           `json:"tmdbId"`
	ImdbID     string        `json:"imdbId"`
	Genres     []string      `json:"genres"`
	HasFile    bool          `json:"hasFile"`
	Adult      bool          `json:"adult"`
	Source     string        `json:"source"`
	Reason     string        `json:"reason"`
	Warnings   []string      `json:"warnings"`
	Pending    bool          `json:"pending"`
	Scheduled  bool          `json:"scheduled"`
	Attempts   int           `json:"attempts"`
	RetryETA   string        `json:"retryEta"`
	LastCheck  string        `json:"lastCheck"`
	RadarrLink string        `json:"radarrLink"`
	FilePath   string        `json:"filePath,omitempty"`
	Relative   string        `json:"relativePath,omitempty"`
	BHD        trackerStatus `json:"bhd"`
	ATH        trackerStatus `json:"ath"`
	RawMovie   *radarr.Movie `json:"-"`
}

type moviesCollection struct {
	Rows               []movieRow
	Message            string
	AdultCount         int
	MetadataConfigured bool
	Progress           progressState
	QueueDepth         int
	RadarrBaseURL      string
	RadarrAvailable    bool
	TrackerReadiness   []trackerStatus
}

func (s *Server) collectMovies(ctx context.Context) (moviesCollection, error) {
	if s == nil {
		return moviesCollection{}, errors.New("server is nil")
	}

	if cached, err, ok := s.cachedMoviesCollection(); ok {
		return cached, err
	}

	collection, err := s.buildMoviesCollection(ctx)
	s.storeMoviesCollection(collection, err)
	return collection, err
}

func (s *Server) buildMoviesCollection(ctx context.Context) (moviesCollection, error) {
	collection := moviesCollection{}

	cfg := s.configCopy()
	collection.RadarrBaseURL = strings.TrimRight(strings.TrimSpace(cfg.RadarrURL), "/")
	analyzer := s.analyzer()
	collection.MetadataConfigured = analyzer != nil

	allowQueue := analyzer != nil && !s.isLibrarySyncPaused()

	movies, stale, err := s.getRadarrMovies(ctx, false)
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) && len(movies) == 0 {
			collection.Message = "Radarr is not configured yet. Update settings to connect."
			return collection, errRadarrUnavailable
		}
		friendlyErr := friendlyRadarrError(err, radarrMoviesRequestTimeout)
		if friendlyErr == "" {
			friendlyErr = err.Error()
		}
		if len(movies) == 0 {
			collection.Message = "Failed to load movies from Radarr: " + friendlyErr
			return collection, fmt.Errorf("radarr movies: %w", err)
		}
		if stale {
			fallback := "Radarr request failed"
			if friendlyErr != "" {
				fallback += " (" + friendlyErr + ")"
			}
			fallback += ". Showing cached library data."
			if collection.Message != "" {
				collection.Message = collection.Message + " · " + fallback
			} else {
				collection.Message = fallback
			}
		}
	}
	collection.RadarrAvailable = err == nil
	movies, hidden := filterRadarrMovies(movies, cfg)
	mediaInfoScan := s.populateMediaInfos(ctx, movies)
	filterMessage := ""
	if hidden > 0 {
		filterMessage = fmt.Sprintf("%d title(s) hidden by current filters.", hidden)
	}
	if len(movies) == 0 {
		if hidden > 0 {
			collection.Message = "No movies match the current filters."
		} else {
			collection.Message = "Radarr returned an empty library."
		}
		return collection, nil
	}

	ids := make([]int, 0, len(movies))
	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	entryMap, _ := s.analysis.Snapshot(ids)

	completeCount := 0
	pendingCount := 0
	scheduledCount := 0
	queuedThisRequest := 0
	const maxImmediateQueue = 8

	var nextRetry time.Time
	now := time.Now()

	for _, m := range movies {
		row := movieRow{
			ID:      m.ID,
			Title:   m.Title,
			Year:    m.Year,
			TmdbID:  m.TmdbID,
			ImdbID:  m.ImdbID,
			Genres:  append([]string(nil), m.Genres...),
			HasFile: m.HasFile,
		}
		if rel := strings.TrimSpace(m.MovieFile.RelativePath); rel != "" {
			row.Relative = rel
		}
		if path := strings.TrimSpace(m.MovieFile.Path); path != "" {
			row.FilePath = path
		}
		movieCopy := m
		row.RawMovie = &movieCopy
		row.BHD = evaluateBHDCompliance(m)
		row.ATH = evaluateATHCompliance(m)
		if collection.RadarrBaseURL != "" {
			identifier := m.ID
			if m.TmdbID != 0 {
				identifier = m.TmdbID
			}
			row.RadarrLink = fmt.Sprintf("%s/movie/%d", collection.RadarrBaseURL, identifier)
		}
		if err := mediaInfoScan.Failures[m.ID]; err != nil {
			row.Warnings = append(row.Warnings, "MediaInfo scan failed: "+err.Error())
		}

		if analyzer != nil {
			fingerprint := analysisFingerprint(m)
			entry, ok := entryMap[m.ID]
			if !ok {
				entry = s.analysis.EnsureEntry(m.ID)
				entryMap[m.ID] = entry
			}

			if entry.Fingerprint != fingerprint {
				if allowQueue {
					entry = s.analysis.ForceEnqueue(m.ID, toAnalyzeMovie(m), fingerprint)
					entryMap[m.ID] = entry
				}
			}

			if allowQueue && !entry.Pending && !entry.Complete && queuedThisRequest < maxImmediateQueue {
				queued := s.analysis.Enqueue(m.ID, toAnalyzeMovie(m), fingerprint)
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
					collection.AdultCount++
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
				if !entry.RetryAt.IsZero() && entry.RetryAt.After(now) {
					row.RetryETA = entry.RetryAt.Local().Format("15:04")
					if nextRetry.IsZero() || entry.RetryAt.Before(nextRetry) {
						nextRetry = entry.RetryAt
					}
				}
				if !allowQueue {
					row.Warnings = append(row.Warnings, "Automatic library sync is paused.")
				}
				row.Warnings = append(row.Warnings, "Awaiting background analysis…")
				if entry.Attempts > 0 {
					row.Attempts = entry.Attempts
				}
			}
		} else {
			row.Warnings = append(row.Warnings, "Metadata lookups are disabled. Provide TMDB and/or OMDb API keys in Settings.")
		}

		collection.Rows = append(collection.Rows, row)
	}

	collection.Progress = progressState{
		Total:     len(movies),
		Complete:  completeCount,
		Pending:   pendingCount,
		Scheduled: scheduledCount,
	}
	if collection.Progress.Total > 0 {
		collection.Progress.Percent = (float64(collection.Progress.Complete) / float64(collection.Progress.Total)) * 100
	}
	if !nextRetry.IsZero() {
		collection.Progress.NextRetry = nextRetry.Local().Format("15:04")
	}
	backlog := collection.Progress.Pending + collection.Progress.Scheduled
	remaining := collection.Progress.Total - collection.Progress.Complete
	if remaining > backlog {
		backlog = remaining
	}
	if analyzer != nil && backlog > 0 {
		if eta := s.analysis.EstimateRemaining(backlog); eta > 0 {
			etaSeconds := int(eta / time.Second)
			if eta%time.Second != 0 {
				etaSeconds++
			}
			collection.Progress.ETASeconds = etaSeconds
			collection.Progress.ETA = formatApproxDuration(eta)
		}
	}
	collection.QueueDepth = s.analysis.QueueDepth()
	collection.TrackerReadiness = buildTrackerReadiness(collection.MetadataConfigured, collection.RadarrAvailable, movies, mediaInfoScan)

	if collection.AdultCount == 0 && analyzer != nil && completeCount == len(collection.Rows) {
		collection.Message = "No adult content detected in your library."
	}
	if filterMessage != "" {
		if collection.Message != "" {
			collection.Message = collection.Message + " · " + filterMessage
		} else {
			collection.Message = filterMessage
		}
	}

	return collection, nil
}

func (s *Server) cachedMoviesCollection() (moviesCollection, error, bool) {
	if s == nil {
		return moviesCollection{}, nil, false
	}

	s.moviesCollectionMu.Lock()
	defer s.moviesCollectionMu.Unlock()

	if s.moviesCollectionFetched.IsZero() {
		return moviesCollection{}, nil, false
	}
	if time.Since(s.moviesCollectionFetched) > moviesCollectionCacheTTL {
		return moviesCollection{}, nil, false
	}
	cached := cloneMoviesCollection(s.moviesCollectionCache)
	return cached, s.moviesCollectionErr, true
}

func (s *Server) storeMoviesCollection(collection moviesCollection, err error) {
	if s == nil {
		return
	}

	s.moviesCollectionMu.Lock()
	s.moviesCollectionCache = cloneMoviesCollection(collection)
	s.moviesCollectionErr = err
	s.moviesCollectionFetched = time.Now()
	s.moviesCollectionMu.Unlock()
}

func (s *Server) invalidateMoviesCollection() {
	if s == nil {
		return
	}

	s.moviesCollectionMu.Lock()
	s.moviesCollectionCache = moviesCollection{}
	s.moviesCollectionErr = nil
	s.moviesCollectionFetched = time.Time{}
	s.moviesCollectionMu.Unlock()
}

func cloneMoviesCollection(in moviesCollection) moviesCollection {
	out := in
	out.Rows = cloneMovieRows(in.Rows)
	out.TrackerReadiness = cloneTrackerStatuses(in.TrackerReadiness)
	return out
}

func cloneMovieRows(rows []movieRow) []movieRow {
	if len(rows) == 0 {
		return nil
	}
	out := make([]movieRow, len(rows))
	for i, row := range rows {
		cloned := row
		if len(row.Genres) > 0 {
			cloned.Genres = cloneStringSlice(row.Genres)
		}
		if len(row.Warnings) > 0 {
			cloned.Warnings = cloneStringSlice(row.Warnings)
		}
		if row.RawMovie != nil {
			movieCopy := cloneRadarrMovie(*row.RawMovie)
			cloned.RawMovie = &movieCopy
		}
		out[i] = cloned
	}
	return out
}

func cloneTrackerStatuses(in []trackerStatus) []trackerStatus {
	if len(in) == 0 {
		return nil
	}
	out := make([]trackerStatus, len(in))
	copy(out, in)
	return out
}

func cloneStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

type trackerStatus struct {
	Tracker string `json:"tracker"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
}

const (
	trackerStatusUnknown = "unknown"
	trackerStatusPass    = "pass"
	trackerStatusFail    = "fail"
)

func evaluateBHDCompliance(movie radarr.Movie) trackerStatus {
	status := trackerStatus{Tracker: "BHD", Status: trackerStatusUnknown}

	if !movie.HasFile {
		status.Reason = "No file is currently available in Radarr."
		return status
	}
	file := movie.MovieFile
	if file.ID == 0 {
		status.Reason = "Radarr has not provided movie file metadata yet."
		return status
	}

	if isBannedReleaseGroup(file.ReleaseGroup) {
		return trackerStatus{Tracker: "BHD", Status: trackerStatusFail, Reason: "Banned release group."}
	}

	if ext := normalisedExtension(file); ext == ".rar" || ext == ".zip" {
		return trackerStatus{Tracker: "BHD", Status: trackerStatusFail, Reason: "Compressed archives are prohibited."}
	}

	if isPreRetailSource(file.Quality.Quality.Name, file.Quality.Quality.Source) {
		return trackerStatus{Tracker: "BHD", Status: trackerStatusFail, Reason: "Pre-retail sources are not allowed."}
	}

	resolution := file.Quality.Quality.Resolution
	if resolution == 0 {
		resolution = file.MediaInfo.Height
	}
	if resolution == 0 {
		status.Reason = "Resolution information is unavailable."
		return status
	}
	if resolution < 720 {
		return trackerStatus{Tracker: "BHD", Status: trackerStatusFail, Reason: "Resolution below 720p."}
	}

	english, known := hasEnglishAudio(file)
	if !known {
		status.Reason = "Audio language metadata is unavailable."
		return status
	}
	if !english {
		return trackerStatus{Tracker: "BHD", Status: trackerStatusFail, Reason: "English audio is required for BHD uploads."}
	}

	return trackerStatus{Tracker: "BHD", Status: trackerStatusPass}
}

func evaluateATHCompliance(movie radarr.Movie) trackerStatus {
	status := trackerStatus{Tracker: "ATH", Status: trackerStatusUnknown}

	if !movie.HasFile {
		status.Reason = "No file is currently available in Radarr."
		return status
	}
	file := movie.MovieFile
	if file.ID == 0 {
		status.Reason = "Radarr has not provided movie file metadata yet."
		return status
	}

	if ext := normalisedExtension(file); ext == ".rar" || ext == ".zip" {
		return trackerStatus{Tracker: "ATH", Status: trackerStatusFail, Reason: "Compressed archives are not permitted."}
	}

	if isPreRetailSource(file.Quality.Quality.Name, file.Quality.Quality.Source) {
		return trackerStatus{Tracker: "ATH", Status: trackerStatusFail, Reason: "Pre-retail sources are not allowed."}
	}

	resolution := file.Quality.Quality.Resolution
	if resolution == 0 {
		resolution = file.MediaInfo.Height
	}
	if resolution == 0 {
		status.Reason = "Resolution information is unavailable."
		return status
	}
	if resolution < 480 {
		return trackerStatus{Tracker: "ATH", Status: trackerStatusFail, Reason: "Resolution below 480p."}
	}

	english, known := hasEnglishAudio(file)
	if !known {
		status.Reason = "Audio language metadata is unavailable."
		return status
	}
	if !english {
		return trackerStatus{Tracker: "ATH", Status: trackerStatusFail, Reason: "English audio is required for ATH uploads."}
	}

	return trackerStatus{Tracker: "ATH", Status: trackerStatusPass}
}

func buildTrackerReadiness(metadataConfigured, radarrAvailable bool, movies []radarr.Movie, scan mediaInfoScanSummary) []trackerStatus {
	readiness := make([]trackerStatus, 0, 2)

	metadataStatus := trackerStatus{Tracker: "TMDB metadata", Status: trackerStatusUnknown}
	if !metadataConfigured {
		metadataStatus.Status = trackerStatusFail
		metadataStatus.Reason = "Configure TMDB, OMDb, or IMDb keys to enable metadata checks."
	} else {
		missingIDs := 0
		for _, movie := range movies {
			if movie.TmdbID == 0 && strings.TrimSpace(movie.ImdbID) == "" {
				missingIDs++
			}
		}
		if missingIDs > 0 {
			metadataStatus.Status = trackerStatusFail
			metadataStatus.Reason = fmt.Sprintf("%d title(s) missing TMDB/IMDb identifiers.", missingIDs)
		} else {
			metadataStatus.Status = trackerStatusPass
			metadataStatus.Reason = "Metadata lookups enabled."
		}
	}
	readiness = append(readiness, metadataStatus)

	mediainfoStatus := trackerStatus{Tracker: "Local MediaInfo", Status: trackerStatusUnknown}
	totalFiles := 0
	withInfo := 0
	missingInfo := 0
	for _, movie := range movies {
		if !movie.HasFile || movie.MovieFile.ID == 0 {
			continue
		}
		totalFiles++
		if hasSufficientMediaInfo(movie.MovieFile) {
			withInfo++
		} else {
			missingInfo++
		}
	}

	failureCount := len(scan.Failures)

	switch {
	case !scan.RunnerAvailable:
		if totalFiles == 0 {
			mediainfoStatus.Reason = "No movie files available for scanning."
		} else {
			mediainfoStatus.Status = trackerStatusFail
			mediainfoStatus.Reason = "Configure the MediaInfo binary and library root to enable local scans."
		}
	case !radarrAvailable:
		mediainfoStatus.Status = trackerStatusFail
		mediainfoStatus.Reason = "Radarr connection failed."
	case len(movies) == 0:
		mediainfoStatus.Reason = "No movies returned from Radarr."
	case totalFiles == 0:
		mediainfoStatus.Reason = "No movie files available for scanning."
	case withInfo == 0:
		mediainfoStatus.Status = trackerStatusFail
		if failureCount > 0 {
			mediainfoStatus.Reason = fmt.Sprintf("MediaInfo scan failed for %d file(s).", failureCount)
		} else {
			mediainfoStatus.Reason = "MediaInfo metadata missing for all files."
		}
	case scan.Successes == 0:
		mediainfoStatus.Status = trackerStatusFail
		if failureCount > 0 {
			mediainfoStatus.Reason = fmt.Sprintf("MediaInfo scan failed for %d file(s).", failureCount)
		} else {
			mediainfoStatus.Reason = "MediaInfo scans did not return any metadata."
		}
	default:
		mediainfoStatus.Status = trackerStatusPass
		switch {
		case failureCount > 0 && missingInfo > 0:
			mediainfoStatus.Reason = fmt.Sprintf("%d file(s) missing MediaInfo metadata; %d scan(s) failed.", missingInfo, failureCount)
		case failureCount > 0:
			mediainfoStatus.Reason = fmt.Sprintf("MediaInfo scan failed for %d file(s).", failureCount)
		case missingInfo > 0:
			mediainfoStatus.Reason = fmt.Sprintf("%d file(s) missing MediaInfo metadata.", missingInfo)
		default:
			mediainfoStatus.Reason = "MediaInfo metadata available from local scans."
		}
	}
	readiness = append(readiness, mediainfoStatus)

	return readiness
}

func hasSufficientMediaInfo(file radarr.MovieFile) bool {
	if file.ID == 0 {
		return false
	}
	if file.Quality.Quality.Resolution > 0 {
		return true
	}
	if file.MediaInfo.Height > 0 || file.MediaInfo.Width > 0 {
		return true
	}
	if strings.TrimSpace(file.MediaInfo.AudioLanguages) != "" {
		return true
	}
	if strings.TrimSpace(file.ReleaseGroup) != "" {
		return true
	}
	return false
}

func normalisedExtension(file radarr.MovieFile) string {
	path := strings.TrimSpace(file.RelativePath)
	if path == "" {
		path = strings.TrimSpace(file.Path)
	}
	if path == "" {
		return ""
	}
	return strings.ToLower(filepath.Ext(path))
}

func isPreRetailSource(parts ...string) bool {
	combined := strings.ToLower(strings.Join(parts, " "))
	banned := []string{"cam", "telesync", "ts", "tc", "r5", "dvdscr"}
	for _, term := range banned {
		if strings.Contains(combined, term) {
			return true
		}
	}
	return false
}

func isBannedReleaseGroup(group string) bool {
	if group == "" {
		return false
	}
	banned := map[string]struct{}{
		"ift":        {},
		"sicario":    {},
		"tommy":      {},
		"x0r":        {},
		"nikt0":      {},
		"evo":        {},
		"fgt":        {},
		"d3g":        {},
		"megusta":    {},
		"yify":       {},
		"tigole":     {},
		"tekno3d":    {},
		"prores":     {},
		"mezrips":    {},
		"c4k":        {},
		"rarbg":      {},
		"4k4u":       {},
		"easports":   {},
		"realhd":     {},
		"telly":      {},
		"aoc":        {},
		"wks":        {},
		"sasukeduck": {},
		"crucible":   {},
	}
	_, found := banned[strings.ToLower(strings.TrimSpace(group))]
	return found
}

func hasEnglishAudio(file radarr.MovieFile) (bool, bool) {
	langs := collectAudioLanguages(file)
	if len(langs) == 0 {
		return false, false
	}
	for _, lang := range langs {
		if isEnglishLanguage(lang) {
			return true, true
		}
	}
	return false, true
}

func collectAudioLanguages(file radarr.MovieFile) []string {
	seen := make(map[string]struct{})
	var langs []string

	add := func(raw string) {
		cleaned := cleanLanguageName(raw)
		if cleaned == "" {
			return
		}
		if _, ok := seen[cleaned]; ok {
			return
		}
		seen[cleaned] = struct{}{}
		langs = append(langs, cleaned)
	}

	for _, lang := range file.Languages {
		add(lang.Name)
	}

	for _, token := range splitLanguageTokens(file.MediaInfo.AudioLanguages) {
		add(token)
	}

	return langs
}

func cleanLanguageName(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return ""
	}

	if idx := strings.IndexAny(trimmed, "(["); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	trimmed = strings.Trim(trimmed, "-:.")
	if trimmed == "" {
		return ""
	}
	return trimmed
}

func splitLanguageTokens(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', '/', '|', '&', '+', ';', '\n', '\r':
			return true
		}
		return false
	})

	if len(tokens) == 0 {
		return []string{raw}
	}
	return tokens
}

func isEnglishLanguage(lang string) bool {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		return false
	}

	if strings.Contains(lang, "english") {
		return true
	}

	switch lang {
	case "en", "eng":
		return true
	}

	if strings.HasPrefix(lang, "en-") {
		return true
	}

	return false
}

func paginateMovies(rows []movieRow, page, perPage int) ([]movieRow, int, int) {
	if perPage <= 0 {
		perPage = defaultMoviesPerPage
	}
	total := len(rows)
	if total == 0 {
		return nil, 1, 0
	}

	totalPages := (total + perPage - 1) / perPage
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}

	start := (page - 1) * perPage
	end := start + perPage
	if end > total {
		end = total
	}

	return rows[start:end], page, totalPages
}

func parsePositiveInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func clampPerPage(perPage int) int {
	if perPage <= 0 {
		return defaultMoviesPerPage
	}
	if perPage > maxMoviesPerPage {
		return maxMoviesPerPage
	}
	return perPage
}

func sortMovieRows(rows []movieRow, sortKey string) []movieRow {
	if len(rows) == 0 {
		return nil
	}
	sorted := append([]movieRow(nil), rows...)
	switch sortKey {
	case "title":
		sort.SliceStable(sorted, func(i, j int) bool {
			li := strings.ToLower(sorted[i].Title)
			lj := strings.ToLower(sorted[j].Title)
			if li == lj {
				return sorted[i].Year < sorted[j].Year
			}
			return li < lj
		})
	case "year":
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].Year == sorted[j].Year {
				return strings.ToLower(sorted[i].Title) < strings.ToLower(sorted[j].Title)
			}
			return sorted[i].Year < sorted[j].Year
		})
	case "status":
		fallthrough
	default:
		sort.SliceStable(sorted, func(i, j int) bool {
			pi := statusPriority(sorted[i])
			pj := statusPriority(sorted[j])
			if pi == pj {
				return strings.ToLower(sorted[i].Title) < strings.ToLower(sorted[j].Title)
			}
			return pi < pj
		})
	}
	return sorted
}

func statusPriority(row movieRow) int {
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

func filterMovieRows(rows []movieRow, statusFilter string) []movieRow {
	if len(rows) == 0 || statusFilter == "" {
		return rows
	}
	filtered := make([]movieRow, 0, len(rows))
	for _, row := range rows {
		if matchesStatusFilter(row, statusFilter) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func matchesStatusFilter(row movieRow, statusFilter string) bool {
	switch statusFilter {
	case "queued":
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
