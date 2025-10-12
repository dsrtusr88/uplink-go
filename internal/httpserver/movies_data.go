package httpserver

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMoviesPerPage = 10
	maxMoviesPerPage     = 200
)

var errRadarrUnavailable = errors.New("radarr unavailable")

type movieRow struct {
	ID         int      `json:"id"`
	Title      string   `json:"title"`
	Year       int      `json:"year"`
	TmdbID     int      `json:"tmdbId"`
	ImdbID     string   `json:"imdbId"`
	Genres     []string `json:"genres"`
	HasFile    bool     `json:"hasFile"`
	Adult      bool     `json:"adult"`
	Source     string   `json:"source"`
	Reason     string   `json:"reason"`
	Warnings   []string `json:"warnings"`
	Pending    bool     `json:"pending"`
	Scheduled  bool     `json:"scheduled"`
	Attempts   int      `json:"attempts"`
	RetryETA   string   `json:"retryEta"`
	LastCheck  string   `json:"lastCheck"`
	RadarrLink string   `json:"radarrLink"`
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
}

func (s *Server) collectMovies(ctx context.Context) (moviesCollection, error) {
	collection := moviesCollection{}

	cfg := s.configCopy()
	collection.RadarrBaseURL = strings.TrimRight(strings.TrimSpace(cfg.RadarrURL), "/")
	analyzer := s.analyzer()
	collection.MetadataConfigured = analyzer != nil

	movies, stale, err := s.getRadarrMovies(ctx, false)
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) && len(movies) == 0 {
			collection.Message = "Radarr is not configured yet. Update settings to connect."
			return collection, errRadarrUnavailable
		}
		friendlyErr := friendlyRadarrError(err, 0)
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
		if collection.RadarrBaseURL != "" {
			identifier := m.ID
			if m.TmdbID != 0 {
				identifier = m.TmdbID
			}
			row.RadarrLink = fmt.Sprintf("%s/movie/%d", collection.RadarrBaseURL, identifier)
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
