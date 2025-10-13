package config

import (
	"strings"
	"testing"
)

func TestBuildUploadAssistantConfig(t *testing.T) {
	entries := []UploadAssistantEntry{
		{Section: "DEFAULT", Key: "tmdb_api", Type: UploadAssistantValueString, Value: "abc123"},
		{Section: "DEFAULT", Key: "update_notification", Type: UploadAssistantValueBool, Value: "true"},
		{Section: "IMAGES", Key: "splash", Type: UploadAssistantValueList, Values: []string{"one", "two"}},
		{Section: "TRACKERS", Key: "default_trackers", Type: UploadAssistantValueString, Value: "PTP"},
		{Section: "TRACKERS", Subsection: "PTP", Key: "api_key", Type: UploadAssistantValueString, Value: "xyz"},
		{Section: "TRACKERS", Subsection: "PTP", Key: "anon", Type: UploadAssistantValueBool, Value: "false"},
	}

	got, err := BuildUploadAssistantConfig(entries)
	if err != nil {
		t.Fatalf("BuildUploadAssistantConfig: %v", err)
	}

	want := "config = {\n" +
		"    \"DEFAULT\": {\n" +
		"        \"tmdb_api\": \"abc123\",\n" +
		"        \"update_notification\": True,\n" +
		"    },\n" +
		"    \"IMAGES\": {\n" +
		"        \"splash\": [\"one\", \"two\"],\n" +
		"    },\n" +
		"    \"TRACKERS\": {\n" +
		"        \"default_trackers\": \"PTP\",\n" +
		"        \"PTP\": {\n" +
		"            \"anon\": False,\n" +
		"            \"api_key\": \"xyz\",\n" +
		"        },\n" +
		"    },\n" +
		"}\n"

	if got != want {
		t.Fatalf("unexpected config output:\n--- want ---\n%s--- got ---\n%s", want, got)
	}
}

func TestBuildUploadAssistantConfigNormalizesTrackers(t *testing.T) {
	entries := []UploadAssistantEntry{
		{Section: "TRACKERS", Key: "default_trackers", Type: UploadAssistantValueString, Value: "ptp, invalid, bhd"},
		{Section: "TRACKERS", Subsection: "ptp", Key: "api_key", Type: UploadAssistantValueString, Value: "xyz"},
		{Section: "TRACKERS", Subsection: "BHD", Key: "anon", Type: UploadAssistantValueBool, Value: "false"},
		{Section: "TRACKERS", Key: "allow_fallback", Type: UploadAssistantValueBool, Value: "true"},
	}

	got, err := BuildUploadAssistantConfig(entries)
	if err != nil {
		t.Fatalf("BuildUploadAssistantConfig: %v", err)
	}

	if !strings.Contains(got, "\"default_trackers\": \"PTP, BHD\"") {
		t.Fatalf("expected sanitized default trackers, got:\n%s", got)
	}
	if !strings.Contains(got, "\"PTP\": {") || !strings.Contains(got, "\"BHD\": {") {
		t.Fatalf("expected tracker subsections to be normalized, got:\n%s", got)
	}
	if !strings.Contains(got, "\"allow_fallback\": True") {
		t.Fatalf("expected other TRACKERS fields to remain, got:\n%s", got)
	}
}

func TestBuildUploadAssistantConfigAddsMissingDefaultTrackers(t *testing.T) {
	entries := []UploadAssistantEntry{
		{Section: "TRACKERS", Subsection: "ath", Key: "api_key", Type: UploadAssistantValueString, Value: "abc"},
		{Section: "TRACKERS", Subsection: "BHD", Key: "api_key", Type: UploadAssistantValueString, Value: "xyz"},
	}

	got, err := BuildUploadAssistantConfig(entries)
	if err != nil {
		t.Fatalf("BuildUploadAssistantConfig: %v", err)
	}

	if !strings.Contains(got, "\"default_trackers\": \"ATH, BHD\"") {
		t.Fatalf("expected default trackers to include active subsections, got:\n%s", got)
	}
}

func TestUploadAssistantConfigPyPrefersEntries(t *testing.T) {
	cfg := Config{
		UploadAssistantConfig: "legacy",
		UploadAssistantEntries: []UploadAssistantEntry{
			{Section: "DEFAULT", Key: "tmdb_api", Type: UploadAssistantValueString, Value: "abc"},
		},
		TMDBKey: "should-not-overwrite",
	}
	got, err := cfg.UploadAssistantConfigPy()
	if err != nil {
		t.Fatalf("UploadAssistantConfigPy: %v", err)
	}
	if got == "" {
		t.Fatalf("expected rendered config, got empty string")
	}
	if got == "legacy" {
		t.Fatalf("expected structured config to override legacy string")
	}
}

func TestUploadAssistantConfigPyInjectsTMDBKey(t *testing.T) {
	cfg := Config{TMDBKey: "abc123"}
	got, err := cfg.UploadAssistantConfigPy()
	if err != nil {
		t.Fatalf("UploadAssistantConfigPy: %v", err)
	}
	if !strings.Contains(got, `"tmdb_api": "abc123"`) {
		t.Fatalf("expected rendered config to contain tmdb key, got:\n%s", got)
	}
}

func TestMarshalAndUnmarshalUploadAssistantEntries(t *testing.T) {
	entries := []UploadAssistantEntry{
		{Section: "DEFAULT", Key: "tmdb_api", Type: UploadAssistantValueString, Value: "abc"},
		{Section: "TRACKERS", Subsection: "PTP", Key: "anon", Type: UploadAssistantValueBool, Value: "false"},
	}
	raw, err := MarshalUploadAssistantEntries(entries)
	if err != nil {
		t.Fatalf("MarshalUploadAssistantEntries: %v", err)
	}
	decoded, err := UnmarshalUploadAssistantEntries(raw)
	if err != nil {
		t.Fatalf("UnmarshalUploadAssistantEntries: %v", err)
	}
	if len(decoded) != len(entries) {
		t.Fatalf("expected %d entries, got %d", len(entries), len(decoded))
	}
	for i := range entries {
		if decoded[i].Section != entries[i].Section || decoded[i].Key != entries[i].Key || decoded[i].Type != entries[i].Type {
			t.Fatalf("entry %d mismatch: %#v vs %#v", i, decoded[i], entries[i])
		}
	}
}
