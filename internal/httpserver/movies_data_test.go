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
