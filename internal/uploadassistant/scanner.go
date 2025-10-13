package uploadassistant

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

// AvailabilityStatus represents the outcome of checking a tracker for an existing release.
type AvailabilityStatus string

const (
	// AvailabilityUnknown indicates the tracker lookup could not determine the state.
	AvailabilityUnknown AvailabilityStatus = "unknown"
	// AvailabilityMissing means the tracker does not currently list the release.
	AvailabilityMissing AvailabilityStatus = "missing"
	// AvailabilityExistsWeaker indicates the tracker lists a release but the local file is higher quality.
	AvailabilityExistsWeaker AvailabilityStatus = "exists_weaker"
	// AvailabilityExistsBetter indicates the tracker already has an equivalent or superior release.
	AvailabilityExistsBetter AvailabilityStatus = "exists_better"
)

// Availability captures the lookup result for a tracker.
type Availability struct {
	Tracker string             `json:"tracker"`
	Status  AvailabilityStatus `json:"status"`
	Detail  string             `json:"detail,omitempty"`
}

// TrackerLookup resolves availability information for a tracker/movie pair.
type TrackerLookup interface {
	Lookup(ctx context.Context, tracker string, movie radarr.Movie) (Availability, error)
}

// StaticTrackerLookup returns a fixed availability regardless of input.
type StaticTrackerLookup struct {
	Availability Availability
}

// Lookup implements TrackerLookup.
func (s StaticTrackerLookup) Lookup(_ context.Context, tracker string, _ radarr.Movie) (Availability, error) {
	out := s.Availability
	if strings.TrimSpace(out.Tracker) == "" {
		out.Tracker = tracker
	}
	if out.Status == "" {
		out.Status = AvailabilityUnknown
	}
	return out, nil
}

// Scanner ensures tracker lookups are throttled.
type Scanner struct {
	mu       sync.Mutex
	trackers []string
	ttl      time.Duration
	lookup   TrackerLookup

	cache   map[int]map[string]cachedAvailability
	lastRun time.Time
}

type cachedAvailability struct {
	value   Availability
	fetched time.Time
}

// ScannerOption configures a Scanner instance.
type ScannerOption func(*Scanner)

// WithLookup overrides the lookup implementation.
func WithLookup(lookup TrackerLookup) ScannerOption {
	return func(s *Scanner) {
		if lookup != nil {
			s.lookup = lookup
		}
	}
}

// WithTTL adjusts the cache TTL for tracker lookups.
func WithTTL(ttl time.Duration) ScannerOption {
	return func(s *Scanner) {
		if ttl > 0 {
			s.ttl = ttl
		}
	}
}

// NewScanner constructs a Scanner guarding tracker lookups.
func NewScanner(trackers []string, opts ...ScannerOption) *Scanner {
	deduped := dedupeTrackers(trackers)
	scanner := &Scanner{
		trackers: deduped,
		ttl:      6 * time.Hour,
		lookup:   StaticTrackerLookup{Availability: Availability{Status: AvailabilityUnknown}},
		cache:    make(map[int]map[string]cachedAvailability),
	}
	for _, opt := range opts {
		opt(scanner)
	}
	return scanner
}

// Trackers returns the configured tracker codes.
func (s *Scanner) Trackers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.trackers...)
	return out
}

// UpdateTrackers replaces the tracker list and clears stale cache entries.
func (s *Scanner) UpdateTrackers(trackers []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	deduped := dedupeTrackers(trackers)
	s.trackers = deduped
	// Drop cached trackers that are no longer relevant.
	if len(s.cache) == 0 {
		return
	}
	active := make(map[string]struct{}, len(deduped))
	for _, t := range deduped {
		active[t] = struct{}{}
	}
	for movieID, trackerMap := range s.cache {
		for tracker := range trackerMap {
			if _, keep := active[tracker]; !keep {
				delete(trackerMap, tracker)
			}
		}
		if len(trackerMap) == 0 {
			delete(s.cache, movieID)
		}
	}
}

// LastRun returns when the last explicit scan completed.
func (s *Scanner) LastRun() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastRun
}

// NextAllowed returns when a full rescan will run without throttling.
func (s *Scanner) NextAllowed() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastRun.IsZero() {
		return time.Time{}
	}
	return s.lastRun.Add(s.ttl)
}

// Scan refreshes cached availability information for the provided movies.
// When force is false, cached results within the TTL are reused to avoid hitting tracker APIs.
func (s *Scanner) Scan(ctx context.Context, movies []radarr.Movie, force bool) (map[int][]Availability, error) {
	if s == nil {
		return nil, nil
	}
	trackers := s.Trackers()
	results := make(map[int][]Availability, len(movies))
	if len(trackers) == 0 || len(movies) == 0 {
		return results, nil
	}

	now := time.Now()
	var lookupErr error
	didLookup := false

	for _, movie := range movies {
		id := movie.ID
		var perMovie []Availability
		for _, tracker := range trackers {
			cached, ok := s.cached(id, tracker)
			expired := false
			if ok && s.ttl > 0 && now.Sub(cached.fetched) > s.ttl {
				expired = true
			}
			if force || !ok || expired {
				avail, err := s.lookup.Lookup(ctx, tracker, movie)
				didLookup = true
				if err != nil {
					lookupErr = err
					if strings.TrimSpace(avail.Tracker) == "" {
						avail.Tracker = tracker
					}
					if avail.Status == "" {
						avail.Status = AvailabilityUnknown
					}
					if strings.TrimSpace(avail.Detail) == "" {
						avail.Detail = err.Error()
					}
				}
				cached = cachedAvailability{value: normalizeAvailability(tracker, avail), fetched: now}
				s.setCache(id, tracker, cached)
			}
			perMovie = append(perMovie, cached.value)
		}
		results[id] = perMovie
	}

	if didLookup {
		s.mu.Lock()
		s.lastRun = now
		s.mu.Unlock()
	}

	return results, lookupErr
}

func (s *Scanner) cached(movieID int, tracker string) (cachedAvailability, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	trackerMap, ok := s.cache[movieID]
	if !ok {
		return cachedAvailability{}, false
	}
	entry, ok := trackerMap[tracker]
	if !ok {
		return cachedAvailability{}, false
	}
	return entry, true
}

func (s *Scanner) setCache(movieID int, tracker string, entry cachedAvailability) {
	s.mu.Lock()
	defer s.mu.Unlock()
	trackerMap, ok := s.cache[movieID]
	if !ok {
		trackerMap = make(map[string]cachedAvailability)
		s.cache[movieID] = trackerMap
	}
	trackerMap[tracker] = entry
}

func normalizeAvailability(tracker string, avail Availability) Availability {
	if strings.TrimSpace(avail.Tracker) == "" {
		avail.Tracker = tracker
	}
	if avail.Status == "" {
		avail.Status = AvailabilityUnknown
	}
	return avail
}

func dedupeTrackers(trackers []string) []string {
	if len(trackers) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(trackers))
	out := make([]string, 0, len(trackers))
	for _, tracker := range trackers {
		tracker = strings.TrimSpace(tracker)
		if tracker == "" {
			continue
		}
		tracker = strings.ToUpper(tracker)
		if _, ok := seen[tracker]; ok {
			continue
		}
		seen[tracker] = struct{}{}
		out = append(out, tracker)
	}
	sort.Strings(out)
	return out
}
