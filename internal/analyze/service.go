package analyze

import (
	"context"
	"fmt"
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/imdb"
	"github.com/dsrtusr88/uplink-go/internal/omdb"
	"github.com/dsrtusr88/uplink-go/internal/tmdb"
	"github.com/dsrtusr88/uplink-go/internal/tpdb"
)

// Movie represents the metadata needed to analyze a Radarr movie entry.
type Movie struct {
	Title  string
	Year   int
	TmdbID int
	ImdbID string
}

// Result captures the outcome of metadata checks.
type Result struct {
	Adult    bool
	Source   string
	Reason   string
	Warnings []string
}

// Service orchestrates metadata lookups against TPDB/TMDB/OMDb/IMDb.
type Service struct {
	tmdb *tmdb.Client
	omdb *omdb.Client
	imdb *imdb.Client
	tpdb *tpdb.Client
}

// NewService wires the optional metadata providers.
func NewService(tmdbClient *tmdb.Client, omdbClient *omdb.Client, imdbClient *imdb.Client, tpdbClient *tpdb.Client) *Service {
	if tmdbClient == nil && omdbClient == nil && imdbClient == nil && tpdbClient == nil {
		return nil
	}
	return &Service{tmdb: tmdbClient, omdb: omdbClient, imdb: imdbClient, tpdb: tpdbClient}
}

// Analyze inspects metadata for a movie to determine if it is flagged as adult content.
func (s *Service) Analyze(ctx context.Context, movie Movie) Result {
	var res Result

	if s == nil {
		res.Warnings = append(res.Warnings, "metadata service not configured")
		return res
	}

	if s.tpdb != nil {
		matches, err := s.tpdb.Search(ctx, tpdb.SearchRequest{
			Title:  movie.Title,
			Year:   movie.Year,
			ImdbID: movie.ImdbID,
			TmdbID: movie.TmdbID,
		})
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("tpdb lookup failed: %v", err))
		} else if matches != nil && len(matches.Matches) > 0 {
			res.Adult = true
			res.Source = "TPDB"
			res.Reason = tpdbReason(matches.Matches)
			return res
		}
	}

	if s.tmdb != nil && movie.TmdbID > 0 {
		details, err := s.tmdb.Movie(ctx, movie.TmdbID)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("tmdb lookup failed: %v", err))
		} else if details.Adult {
			res.Adult = true
			res.Source = "TMDB"
			res.Reason = "TMDB flags this title as adult content."
			return res
		}
	}

	if s.omdb != nil && movie.ImdbID != "" {
		details, err := s.omdb.MovieByID(ctx, movie.ImdbID)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("omdb lookup failed: %v", err))
		} else if isOmdbAdult(details) {
			res.Adult = true
			res.Source = "IMDB/OMDb"
			res.Reason = "OMDb metadata indicates adult content."
			return res
		}
	}

	if s.imdb != nil && movie.ImdbID != "" {
		details, err := s.imdb.Title(ctx, movie.ImdbID)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("imdb lookup failed: %v", err))
		} else if isIMDbAdult(details) {
			res.Adult = true
			res.Source = "IMDb"
			res.Reason = "IMDb metadata indicates adult content."
			return res
		}
	}

	return res
}

func tpdbReason(matches []tpdb.Match) string {
	if len(matches) == 0 {
		return "ThePornDB returned a match for this title."
	}

	first := matches[0]
	if first.Title == "" {
		return "ThePornDB returned a matching title."
	}

	if first.Year > 0 {
		return fmt.Sprintf("TPDB match: %s (%d)", first.Title, first.Year)
	}

	return fmt.Sprintf("TPDB match: %s", first.Title)
}

func isOmdbAdult(details *omdb.MovieDetails) bool {
	if details == nil {
		return false
	}

	rated := strings.ToUpper(strings.TrimSpace(details.Rated))
	if rated == "X" || rated == "NC-17" || strings.Contains(rated, "ADULT") {
		return true
	}

	genres := strings.ToLower(details.Genre)
	adultGenres := []string{"adult", "erotica", "porn", "pornography"}
	for _, g := range adultGenres {
		if strings.Contains(genres, g) {
			return true
		}
	}

	return false
}

func isIMDbAdult(details *imdb.TitleDetails) bool {
	if details == nil {
		return false
	}

	rated := strings.ToUpper(strings.TrimSpace(details.ContentRating))
	if rated == "X" || rated == "NC-17" || strings.Contains(rated, "ADULT") {
		return true
	}

	genres := strings.ToLower(details.Genres)
	adultGenres := []string{"adult", "erotica", "porn", "pornography"}
	for _, g := range adultGenres {
		if strings.Contains(genres, g) {
			return true
		}
	}

	return false
}
