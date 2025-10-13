package analyze

import (
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/imdb"
	"github.com/dsrtusr88/uplink-go/internal/omdb"
)

func TestIsOmdbAdult(t *testing.T) {
	t.Run("nil details", func(t *testing.T) {
		if isOmdbAdult(nil) {
			t.Fatalf("expected false for nil details")
		}
	})

	t.Run("nc17 rating not adult", func(t *testing.T) {
		details := &omdb.MovieDetails{Rated: "NC-17", Genre: "Drama"}
		if isOmdbAdult(details) {
			t.Fatalf("expected NC-17 titles to not be treated as adult")
		}
	})

	t.Run("x rating adult", func(t *testing.T) {
		details := &omdb.MovieDetails{Rated: "X", Genre: "Drama"}
		if !isOmdbAdult(details) {
			t.Fatalf("expected X rated titles to be adult")
		}
	})

	t.Run("porn genre adult", func(t *testing.T) {
		details := &omdb.MovieDetails{Rated: "R", Genre: "Romance, Pornography"}
		if !isOmdbAdult(details) {
			t.Fatalf("expected porn genres to be adult")
		}
	})
}

func TestIsIMDbAdult(t *testing.T) {
	t.Run("nil details", func(t *testing.T) {
		if isIMDbAdult(nil) {
			t.Fatalf("expected false for nil details")
		}
	})

	t.Run("nc17 rating not adult", func(t *testing.T) {
		details := &imdb.TitleDetails{ContentRating: "NC-17", Genres: "Drama"}
		if isIMDbAdult(details) {
			t.Fatalf("expected NC-17 titles to not be treated as adult")
		}
	})

	t.Run("x rating adult", func(t *testing.T) {
		details := &imdb.TitleDetails{ContentRating: "X", Genres: "Drama"}
		if !isIMDbAdult(details) {
			t.Fatalf("expected X rated titles to be adult")
		}
	})

	t.Run("porn genre adult", func(t *testing.T) {
		details := &imdb.TitleDetails{ContentRating: "R", Genres: "Drama, Porn"}
		if !isIMDbAdult(details) {
			t.Fatalf("expected porn genres to be adult")
		}
	})
}
