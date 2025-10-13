package httpserver

import "testing"

func TestNormalizeTrackerCodeStripsAccents(t *testing.T) {
	got := normalizeTrackerCode("BrasilJapão-Share")
	want := "BRASILJAPAOSHARE"
	if got != want {
		t.Fatalf("normalizeTrackerCode mismatch: got %q want %q", got, want)
	}
}

func TestCanonicalTrackerCodeFuzzyMatch(t *testing.T) {
	got := canonicalTrackerCode("SkipTheCommercials")
	if got != "STC" {
		t.Fatalf("expected fuzzy alias to resolve to STC, got %q", got)
	}
}

func TestCanonicalTrackerCodeUnknown(t *testing.T) {
	if got := canonicalTrackerCode("Nonexistent Tracker"); got != "" {
		t.Fatalf("expected empty string for unknown tracker, got %q", got)
	}
}
