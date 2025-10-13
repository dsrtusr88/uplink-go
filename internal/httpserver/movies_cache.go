package httpserver

import (
	"context"
	"errors"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

const (
	radarrMoviesCacheTTL      = 30 * time.Second
	radarrMoviesRetryInterval = 5 * time.Second
)

func (s *Server) getRadarrMovies(ctx context.Context, force bool) ([]radarr.Movie, bool, error) {
	if s == nil {
		return nil, false, errors.New("server is nil")
	}

	now := time.Now()

	s.moviesMu.Lock()
	if !force {
		if !s.moviesCacheFetched.IsZero() && now.Sub(s.moviesCacheFetched) <= radarrMoviesCacheTTL {
			movies := cloneRadarrMovies(s.moviesCache)
			err := s.moviesCacheErr
			stale := err != nil
			s.moviesMu.Unlock()
			return movies, stale, err
		}
		if !s.moviesLastAttempt.IsZero() && now.Sub(s.moviesLastAttempt) < radarrMoviesRetryInterval && s.moviesCacheErr != nil {
			movies := cloneRadarrMovies(s.moviesCache)
			err := s.moviesCacheErr
			s.moviesMu.Unlock()
			return movies, len(movies) > 0, err
		}
	}

	client := s.radarrClient()
	if client == nil {
		err := errRadarrUnavailable
		s.moviesCacheErr = err
		if !force && len(s.moviesCache) > 0 {
			movies := cloneRadarrMovies(s.moviesCache)
			s.moviesMu.Unlock()
			return movies, true, err
		}
		s.moviesMu.Unlock()
		return nil, false, err
	}

	if ctx == nil {
		ctx = context.Background()
	}

	s.moviesLastAttempt = now
	s.moviesMu.Unlock()

	movies, err := client.Movies(ctx)
	fetchTime := time.Now()

	s.moviesMu.Lock()
	if err != nil {
		s.moviesCacheErr = err
		if len(s.moviesCache) > 0 {
			moviesCopy := cloneRadarrMovies(s.moviesCache)
			s.moviesMu.Unlock()
			return moviesCopy, true, err
		}
		s.moviesMu.Unlock()
		return nil, false, err
	}

	cached := cloneRadarrMovies(movies)
	s.moviesCache = cached
	s.moviesCacheFetched = fetchTime
	s.moviesCacheErr = nil
	s.moviesMu.Unlock()

	s.invalidateMoviesCollection()

	return cloneRadarrMovies(movies), false, nil
}

func cloneRadarrMovies(in []radarr.Movie) []radarr.Movie {
	if len(in) == 0 {
		return nil
	}
	out := make([]radarr.Movie, len(in))
	for i, movie := range in {
		out[i] = cloneRadarrMovie(movie)
	}
	return out
}

func cloneRadarrMovie(movie radarr.Movie) radarr.Movie {
	if len(movie.Genres) > 0 {
		genres := make([]string, len(movie.Genres))
		copy(genres, movie.Genres)
		movie.Genres = genres
	}
	if len(movie.MovieFile.Languages) > 0 {
		langs := make([]radarr.Language, len(movie.MovieFile.Languages))
		copy(langs, movie.MovieFile.Languages)
		movie.MovieFile.Languages = langs
	}
	return movie
}

func (s *Server) cachedRadarrMovie(id int) (radarr.Movie, bool) {
	if s == nil || id <= 0 {
		return radarr.Movie{}, false
	}

	s.moviesMu.Lock()
	defer s.moviesMu.Unlock()

	for _, movie := range s.moviesCache {
		if movie.ID == id {
			return cloneRadarrMovie(movie), true
		}
	}

	return radarr.Movie{}, false
}
