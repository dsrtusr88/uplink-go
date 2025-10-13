package httpserver

import (
	"testing"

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

func TestBuildTrackerReadinessLocalMediaInfoPending(t *testing.T) {
	movies := []radarr.Movie{{
		ID:      42,
		TmdbID:  1,
		HasFile: true,
		MovieFile: radarr.MovieFile{
			ID: 1,
		},
	}}

	scan := mediaInfoScanSummary{
		RunnerAvailable: true,
		Attempted:       true,
		Pending: map[int]struct{}{
			42: {},
		},
	}

	readiness := buildTrackerReadiness(true, true, movies, scan)
	if len(readiness) != 2 {
		t.Fatalf("expected two readiness entries, got %d", len(readiness))
	}
	local := readiness[1]
	if local.Status != trackerStatusUnknown {
		t.Fatalf("expected unknown status, got %q", local.Status)
	}
	expected := "1 MediaInfo scan(s) queued…"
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
