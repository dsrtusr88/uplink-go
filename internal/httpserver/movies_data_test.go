package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

func TestEvaluateBHDComplianceRequiresEnglishAudio(t *testing.T) {
	movie := baseCompliantMovie()
	movie.MovieFile.MediaInfo.AudioLanguages = "French"

	status := evaluateBHDCompliance(movie)
	if status.Status != trackerStatusFail {
		t.Fatalf("expected fail status, got %q", status.Status)
	}
	if status.Reason != "English audio is required for BHD uploads." {
		t.Fatalf("unexpected reason: %q", status.Reason)
	}

	movie = baseCompliantMovie()
	movie.MovieFile.MediaInfo.AudioLanguages = "English, French"

	status = evaluateBHDCompliance(movie)
	if status.Status != trackerStatusPass {
		t.Fatalf("expected pass status, got %q", status.Status)
	}

	movie = baseCompliantMovie()
	status = evaluateBHDCompliance(movie)
	if status.Status != trackerStatusUnknown {
		t.Fatalf("expected unknown status, got %q", status.Status)
	}
	if status.Reason != "Audio language metadata is unavailable." {
		t.Fatalf("unexpected reason: %q", status.Reason)
	}
}

func TestEvaluateBHDComplianceUsesLanguageList(t *testing.T) {
	movie := baseCompliantMovie()
	movie.MovieFile.Languages = []radarr.Language{{Name: "English"}}

	status := evaluateBHDCompliance(movie)
	if status.Status != trackerStatusPass {
		t.Fatalf("expected pass status, got %q", status.Status)
	}
}

func TestEvaluateATHComplianceRequiresEnglishAudio(t *testing.T) {
	movie := baseCompliantMovie()
	movie.MovieFile.MediaInfo.AudioLanguages = "Spanish"

	status := evaluateATHCompliance(movie)
	if status.Status != trackerStatusFail {
		t.Fatalf("expected fail status, got %q", status.Status)
	}
	if status.Reason != "English audio is required for ATH uploads." {
		t.Fatalf("unexpected reason: %q", status.Reason)
	}

	movie = baseCompliantMovie()
	movie.MovieFile.MediaInfo.AudioLanguages = "English"

	status = evaluateATHCompliance(movie)
	if status.Status != trackerStatusPass {
		t.Fatalf("expected pass status, got %q", status.Status)
	}
}

func TestBuildTrackerReadinessLocalMediaInfoRequiresRunner(t *testing.T) {
	movies := []radarr.Movie{{
		TmdbID:  1,
		HasFile: true,
		MovieFile: radarr.MovieFile{
			ID:        1,
			MediaInfo: radarr.MediaInfo{Height: 1080},
		},
	}}

	scan := mediaInfoScanSummary{RunnerAvailable: false}
	readiness := buildTrackerReadiness(true, true, movies, scan)
	if len(readiness) != 2 {
		t.Fatalf("expected two readiness entries, got %d", len(readiness))
	}
	local := readiness[1]
	if local.Tracker != "Local MediaInfo" {
		t.Fatalf("unexpected tracker label: %q", local.Tracker)
	}
	if local.Status != trackerStatusFail {
		t.Fatalf("expected fail status, got %q", local.Status)
	}
	expected := "Configure the MediaInfo binary and library root to enable local scans."
	if local.Reason != expected {
		t.Fatalf("unexpected reason: %q", local.Reason)
	}
}

func TestBuildTrackerReadinessLocalMediaInfoSuccess(t *testing.T) {
	movies := []radarr.Movie{{
		TmdbID:  1,
		HasFile: true,
		MovieFile: radarr.MovieFile{
			ID:        1,
			MediaInfo: radarr.MediaInfo{Height: 1080, AudioLanguages: "English"},
		},
	}}

	scan := mediaInfoScanSummary{RunnerAvailable: true, Attempted: true, Successes: 1}
	readiness := buildTrackerReadiness(true, true, movies, scan)
	if len(readiness) != 2 {
		t.Fatalf("expected two readiness entries, got %d", len(readiness))
	}
	local := readiness[1]
	if local.Status != trackerStatusPass {
		t.Fatalf("expected pass status, got %q", local.Status)
	}
	expected := "MediaInfo metadata available from local scans."
	if local.Reason != expected {
		t.Fatalf("unexpected reason: %q", local.Reason)
	}
}

func TestBuildTrackerReadinessLocalMediaInfoFailures(t *testing.T) {
	movies := []radarr.Movie{{
		TmdbID:    1,
		HasFile:   true,
		MovieFile: radarr.MovieFile{ID: 1},
	}}

	scan := mediaInfoScanSummary{
		RunnerAvailable: true,
		Attempted:       true,
		Failures: map[int]error{
			0: assertError("scan failed"),
		},
	}
	readiness := buildTrackerReadiness(true, true, movies, scan)
	if len(readiness) != 2 {
		t.Fatalf("expected two readiness entries, got %d", len(readiness))
	}
	local := readiness[1]
	if local.Status != trackerStatusFail {
		t.Fatalf("expected fail status, got %q", local.Status)
	}
	expected := "MediaInfo scan failed for 1 file(s)."
	if local.Reason != expected {
		t.Fatalf("unexpected reason: %q", local.Reason)
	}
}

type assertError string

func (e assertError) Error() string { return string(e) }

func baseCompliantMovie() radarr.Movie {
	return radarr.Movie{
		HasFile: true,
		MovieFile: radarr.MovieFile{
			ID:           1,
			RelativePath: "example.mkv",
			Quality: radarr.Quality{
				Quality: radarr.QualityDetail{Resolution: 1080},
			},
		},
	}
}

func TestCollectMoviesCachesAggregatedCollection(t *testing.T) {
	t.Setenv("UPLINK_CONFIG_PATH", filepath.Join(t.TempDir(), "config.json"))

	movies := []radarr.Movie{{
		ID:      1,
		Title:   "Cached Movie",
		Year:    2024,
		TmdbID:  101,
		ImdbID:  "tt0100101",
		Genres:  []string{"Drama"},
		HasFile: true,
		MovieFile: radarr.MovieFile{
			ID:           10,
			RelativePath: "cached_movie.mkv",
			Path:         "/mnt/movies/cached_movie.mkv",
			Quality:      radarr.Quality{Quality: radarr.QualityDetail{Resolution: 1080}},
		},
	}}

	payload, err := json.Marshal(movies)
	if err != nil {
		t.Fatalf("marshal movies: %v", err)
	}

	var requests int32
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		atomic.AddInt32(&requests, 1)
		if req.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", req.Method)
		}
		if !strings.HasSuffix(req.URL.Path, "/movie") {
			t.Fatalf("unexpected path: %s", req.URL.Path)
		}
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewReader(payload)),
			Request:    req,
		}
		return resp, nil
	})

	srv := &Server{
		cfg:      &config.Config{RadarrURL: "https://radarr.local", RadarrKey: "key"},
		analysis: newAnalysisCoordinator(16, config.Config{}),
	}
	srv.rad = &radarr.Client{
		BaseURL: "https://radarr.local/api/v3",
		APIKey:  "key",
		HTTP:    &http.Client{Transport: transport},
	}

	ctx := context.Background()

	collection1, err := srv.collectMovies(ctx)
	if err != nil {
		t.Fatalf("collect movies first call: %v", err)
	}
	if atomic.LoadInt32(&requests) != 1 {
		t.Fatalf("expected a single Radarr request, got %d", requests)
	}
	if len(collection1.Rows) != 1 {
		t.Fatalf("expected one row, got %d", len(collection1.Rows))
	}

	collection1.Rows[0].Title = "Mutated"

	collection2, err := srv.collectMovies(ctx)
	if err != nil {
		t.Fatalf("collect movies second call: %v", err)
	}
	if atomic.LoadInt32(&requests) != 1 {
		t.Fatalf("expected cached aggregation without new Radarr request, got %d", requests)
	}
	if len(collection2.Rows) != 1 {
		t.Fatalf("expected one row from cache, got %d", len(collection2.Rows))
	}
	if got := collection2.Rows[0].Title; got != "Cached Movie" {
		t.Fatalf("cached row mutated: %s", got)
	}

	movies[0].Title = "Cached Movie Reloaded"
	payload, err = json.Marshal(movies)
	if err != nil {
		t.Fatalf("marshal updated movies: %v", err)
	}

	if _, _, err := srv.getRadarrMovies(ctx, true); err != nil {
		t.Fatalf("force refresh radarr movies: %v", err)
	}
	if atomic.LoadInt32(&requests) != 2 {
		t.Fatalf("expected Radarr refresh after invalidation, got %d", requests)
	}

	collection3, err := srv.collectMovies(ctx)
	if err != nil {
		t.Fatalf("collect movies after refresh: %v", err)
	}
	if len(collection3.Rows) != 1 {
		t.Fatalf("expected one row after refresh, got %d", len(collection3.Rows))
	}
	if got := collection3.Rows[0].Title; got != "Cached Movie Reloaded" {
		t.Fatalf("expected refreshed title, got %s", got)
	}
	if atomic.LoadInt32(&requests) != 2 {
		t.Fatalf("unexpected additional Radarr requests: %d", requests)
	}
}
