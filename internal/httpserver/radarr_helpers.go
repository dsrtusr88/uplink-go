package httpserver

import (
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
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
