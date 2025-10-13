package config

import "testing"

func TestUploadAssistantTrackerCodesFromEntries(t *testing.T) {
	cfg := Config{
		UploadAssistantEntries: []UploadAssistantEntry{
			{Section: "TRACKERS", Subsection: "bhd", Key: "announce_url"},
			{Section: "TRACKERS", Subsection: "ath", Key: "api_key"},
			{Section: "TRACKERS", Key: "default_trackers", Value: "bhd,ath"},
		},
	}
	got := cfg.UploadAssistantTrackerCodes()
	if len(got) != 2 {
		t.Fatalf("expected 2 trackers, got %d (%v)", len(got), got)
	}
	if got[0] != "ATH" || got[1] != "BHD" {
		t.Fatalf("unexpected tracker order/content: %v", got)
	}
}

func TestUploadAssistantTrackerCodesFallback(t *testing.T) {
	cfg := Config{UploadAssistantConfig: "default_trackers = ['bhd','ptp']"}
	got := cfg.UploadAssistantTrackerCodes()
	if len(got) != 2 {
		t.Fatalf("expected 2 trackers, got %d (%v)", len(got), got)
	}
	if got[0] != "BHD" || got[1] != "PTP" {
		t.Fatalf("unexpected tracker order/content: %v", got)
	}
}

func TestUploadAssistantTrackerCodesEmpty(t *testing.T) {
	cfg := Config{}
	if trackers := cfg.UploadAssistantTrackerCodes(); trackers != nil {
		t.Fatalf("expected nil when no trackers configured, got %v", trackers)
	}
}
