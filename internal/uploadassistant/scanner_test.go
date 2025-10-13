package uploadassistant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

type fakeLookup struct {
	results map[string]Availability
	calls   map[string]int
	err     error
}

func (f *fakeLookup) Lookup(_ context.Context, tracker string, _ radarr.Movie) (Availability, error) {
	if f.calls == nil {
		f.calls = make(map[string]int)
	}
	f.calls[tracker]++
	if f.err != nil {
		return Availability{Tracker: tracker, Status: AvailabilityUnknown}, f.err
	}
	if res, ok := f.results[tracker]; ok {
		return res, nil
	}
	return Availability{Tracker: tracker, Status: AvailabilityMissing}, nil
}

func TestScannerCachesResults(t *testing.T) {
	lookup := &fakeLookup{results: map[string]Availability{
		"BHD": {Tracker: "BHD", Status: AvailabilityMissing},
		"ATH": {Tracker: "ATH", Status: AvailabilityExistsWeaker},
	}}
	scanner := NewScanner([]string{"BHD", "ATH"}, WithLookup(lookup), WithTTL(1*time.Hour))

	movie := radarr.Movie{ID: 1, Title: "Example"}
	ctx := context.Background()

	res, err := scanner.Scan(ctx, []radarr.Movie{movie}, false)
	if err != nil {
		t.Fatalf("unexpected scan error: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("expected 1 movie result, got %d", len(res))
	}
	if lookup.calls["BHD"] != 1 || lookup.calls["ATH"] != 1 {
		t.Fatalf("lookup should be invoked once per tracker: %#v", lookup.calls)
	}

	// Second scan should reuse cache and avoid new lookups.
	lookup.calls = make(map[string]int)
	res, err = scanner.Scan(ctx, []radarr.Movie{movie}, false)
	if err != nil {
		t.Fatalf("unexpected scan error: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("expected 1 movie result, got %d", len(res))
	}
	if lookup.calls["BHD"] != 0 || lookup.calls["ATH"] != 0 {
		t.Fatalf("expected cached results to skip lookups, got calls: %#v", lookup.calls)
	}
}

func TestScannerExpiresCache(t *testing.T) {
	lookup := &fakeLookup{results: map[string]Availability{
		"BHD": {Tracker: "BHD", Status: AvailabilityMissing},
	}}
	scanner := NewScanner([]string{"BHD"}, WithLookup(lookup), WithTTL(10*time.Millisecond))

	movie := radarr.Movie{ID: 2}
	ctx := context.Background()

	if _, err := scanner.Scan(ctx, []radarr.Movie{movie}, false); err != nil {
		t.Fatalf("unexpected scan error: %v", err)
	}
	if lookup.calls["BHD"] != 1 {
		t.Fatalf("lookup should be called once, got %#v", lookup.calls)
	}

	time.Sleep(15 * time.Millisecond)
	lookup.calls = make(map[string]int)
	if _, err := scanner.Scan(ctx, []radarr.Movie{movie}, false); err != nil {
		t.Fatalf("unexpected scan error: %v", err)
	}
	if lookup.calls["BHD"] != 1 {
		t.Fatalf("expected cache to expire, got %#v", lookup.calls)
	}
}

func TestScannerPropagatesErrors(t *testing.T) {
	lookup := &fakeLookup{err: errors.New("tracker down")}
	scanner := NewScanner([]string{"BHD"}, WithLookup(lookup), WithTTL(time.Minute))
	movie := radarr.Movie{ID: 3}
	ctx := context.Background()

	res, err := scanner.Scan(ctx, []radarr.Movie{movie}, true)
	if err == nil {
		t.Fatalf("expected scan error")
	}
	got := res[movie.ID][0]
	if got.Status != AvailabilityUnknown {
		t.Fatalf("expected unknown status, got %s", got.Status)
	}
	if got.Detail == "" {
		t.Fatalf("expected error detail to be populated")
	}
}

func TestScannerUpdateTrackersResetsRemoved(t *testing.T) {
	lookup := &fakeLookup{}
	scanner := NewScanner([]string{"BHD", "ATH"}, WithLookup(lookup), WithTTL(time.Hour))
	movie := radarr.Movie{ID: 5}
	ctx := context.Background()

	if _, err := scanner.Scan(ctx, []radarr.Movie{movie}, false); err != nil {
		t.Fatalf("unexpected scan error: %v", err)
	}
	if len(scanner.cache[movie.ID]) != 2 {
		t.Fatalf("expected cache entries for both trackers")
	}

	scanner.UpdateTrackers([]string{"BHD"})
	if len(scanner.cache[movie.ID]) != 1 {
		t.Fatalf("expected tracker cache to be pruned, got %d", len(scanner.cache[movie.ID]))
	}
}
