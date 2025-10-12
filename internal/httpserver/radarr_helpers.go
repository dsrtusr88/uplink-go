package httpserver

import (
	"strconv"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

func toAnalyzeMovie(movie radarr.Movie) analyze.Movie {
	return analyze.Movie{
		Title:  strings.TrimSpace(movie.Title),
		Year:   movie.Year,
		TmdbID: movie.TmdbID,
		ImdbID: strings.TrimSpace(movie.ImdbID),
	}
}

func analysisFingerprint(movie radarr.Movie) string {
	parts := []string{
		strings.TrimSpace(movie.Title),
		strconv.Itoa(movie.Year),
		strconv.Itoa(movie.TmdbID),
		strings.TrimSpace(movie.ImdbID),
	}

	if !movie.LastInfoSync.IsZero() {
		parts = append(parts, movie.LastInfoSync.UTC().Format(time.RFC3339Nano))
	}
	if movie.MovieFile.ID > 0 {
		parts = append(parts, strconv.Itoa(movie.MovieFile.ID))
	}
	if trimmed := strings.TrimSpace(movie.MovieFile.RelativePath); trimmed != "" {
		parts = append(parts, trimmed)
	}
	if trimmed := strings.TrimSpace(movie.MovieFile.Path); trimmed != "" {
		parts = append(parts, trimmed)
	}
	if movie.MovieFile.Size > 0 {
		parts = append(parts, strconv.FormatInt(movie.MovieFile.Size, 10))
	}

	return strings.Join(parts, "|")
}

func filterRadarrMovies(movies []radarr.Movie, cfg config.Config) ([]radarr.Movie, int) {
	filtered := make([]radarr.Movie, 0, len(movies))
	hidden := 0

	includeMonitored := cfg.IncludeMonitored
	includeUnmonitored := cfg.IncludeUnmonitored
	includeMissing := cfg.IncludeMissing
	includeExisting := cfg.IncludeExisting
	if !includeMonitored && !includeUnmonitored {
		includeMonitored = true
		includeUnmonitored = true
	}
	if !includeExisting && !includeMissing {
		includeExisting = true
		includeMissing = true
	}

	for _, movie := range movies {
		if movie.Monitored {
			if !includeMonitored {
				hidden++
				continue
			}
		} else {
			if !includeUnmonitored {
				hidden++
				continue
			}
		}

		if movie.HasFile {
			if !includeExisting {
				hidden++
				continue
			}
		} else {
			if !includeMissing {
				hidden++
				continue
			}
		}

		filtered = append(filtered, movie)
	}

	return filtered, hidden
}
