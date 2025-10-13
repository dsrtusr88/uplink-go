package httpserver

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
	"github.com/dsrtusr88/uplink-go/internal/config"
)

type analysisJob struct {
	id    int
	movie analyze.Movie
}

type analysisEntry struct {
	Pending     bool
	Complete    bool
	Result      analyze.Result
	LastError   string
	Updated     time.Time
	Attempts    int
	RetryAt     time.Time
	Fingerprint string
}

type analysisCoordinator struct {
	mu        sync.RWMutex
	jobs      chan analysisJob
	entries   map[int]*analysisEntry
	once      sync.Once
	store     *analysisStore
	config    string
	listeners map[chan struct{}]struct{}

	avgDuration     time.Duration
	durationSamples int
}

func newAnalysisCoordinator(buffer int, cfg config.Config) *analysisCoordinator {
	if buffer <= 0 {
		buffer = 64
	}
	ac := &analysisCoordinator{
		jobs:      make(chan analysisJob, buffer),
		entries:   make(map[int]*analysisEntry),
		store:     newAnalysisStore(),
		listeners: make(map[chan struct{}]struct{}),
	}
	ac.bootstrap(cfg)
	return ac
}

func (a *analysisCoordinator) Start(s *Server) {
	if a == nil || s == nil {
		return
	}
	a.once.Do(func() {
		go a.worker(s)
	})
}

const (
	analysisRetryBackoff     = 90 * time.Second
	analysisRateWindow       = 750 * time.Millisecond
	analysisMaxRetryBackoff  = 5 * time.Minute
	analysisEstimateFallback = analysisRateWindow + 2*time.Second
)

func (a *analysisCoordinator) worker(s *Server) {
	limiter := time.NewTicker(analysisRateWindow)
	defer limiter.Stop()
	for job := range a.jobs {
		if !a.waitForResume(s) {
			return
		}
		<-limiter.C
		if !a.waitForResume(s) {
			return
		}
		start := time.Now()

		analyzer := s.analyzer()
		if analyzer == nil {
			res := analyze.Result{
				Warnings: []string{"metadata service not configured"},
			}
			a.complete(job.id, res, errors.New("metadata service not configured"))
			a.recordJobDuration(time.Since(start))
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res := analyzer.Analyze(ctx, job.movie)
		cancel()
		a.complete(job.id, res, nil)
		a.recordJobDuration(time.Since(start))
	}
}

func (a *analysisCoordinator) waitForResume(s *Server) bool {
	if s == nil {
		return true
	}
	if !s.isLibrarySyncPaused() {
		return true
	}

	updates := a.Subscribe()
	if updates == nil {
		return !s.isLibrarySyncPaused()
	}
	defer a.Unsubscribe(updates)

	var done <-chan struct{}
	if s.syncCtx != nil {
		done = s.syncCtx.Done()
	}

	for s.isLibrarySyncPaused() {
		if done == nil {
			if _, ok := <-updates; !ok {
				return false
			}
			continue
		}

		select {
		case <-done:
			return false
		case _, ok := <-updates:
			if !ok {
				return false
			}
		}
	}

	return true
}

func (a *analysisCoordinator) recordJobDuration(d time.Duration) {
	if a == nil {
		return
	}
	if d <= 0 {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	const smoothing = 0.2

	if a.durationSamples == 0 {
		a.avgDuration = d
	} else {
		prev := float64(a.avgDuration)
		curr := float64(d)
		a.avgDuration = time.Duration((1-smoothing)*prev + smoothing*curr)
	}
	a.durationSamples++
}

func (a *analysisCoordinator) complete(id int, res analyze.Result, err error) {
	if a == nil {
		return
	}
	a.mu.Lock()
	entry, ok := a.entries[id]
	if !ok {
		entry = &analysisEntry{}
		a.entries[id] = entry
	}
	entry.Pending = false
	entry.Result = res
	entry.Updated = time.Now()

	retryDelay, retryMsg := analysisRetryInfo(res)
	if err != nil {
		entry.LastError = err.Error()
		if !containsWarning(entry.Result.Warnings, entry.LastError) {
			entry.Result.Warnings = append(entry.Result.Warnings, entry.LastError)
		}
	} else if retryDelay > 0 {
		entry.LastError = retryMsg
		if !containsWarning(entry.Result.Warnings, retryMsg) {
			entry.Result.Warnings = append(entry.Result.Warnings, retryMsg)
		}
	} else {
		entry.LastError = ""
	}

	if retryDelay > 0 {
		if retryDelay > analysisMaxRetryBackoff {
			retryDelay = analysisMaxRetryBackoff
		}
		entry.Complete = false
		entry.RetryAt = entry.Updated.Add(retryDelay)
		log.Printf("httpserver: scheduling retry for movie %d in %v due to %s", id, retryDelay, entry.LastError)
	} else {
		entry.Complete = true
		entry.RetryAt = time.Time{}
	}

	a.notifyLocked()
	snapshot := a.persistLocked()
	store := a.store
	a.mu.Unlock()

	if store != nil && snapshot != nil {
		if err := store.Save(snapshot); err != nil {
			log.Printf("httpserver: persist analysis cache: %v", err)
		}
	}
}

func containsWarning(warnings []string, needle string) bool {
	for _, w := range warnings {
		if w == needle {
			return true
		}
	}
	return false
}

func analysisRetryInfo(res analyze.Result) (time.Duration, string) {
	for _, warning := range res.Warnings {
		lower := strings.ToLower(warning)
		switch {
		case strings.Contains(lower, "429"), strings.Contains(lower, "rate limit"):
			return 2 * time.Minute, warning
		case strings.Contains(lower, "timeout"), strings.Contains(lower, "context deadline exceeded"):
			return analysisRetryBackoff, warning
		}
	}
	return 0, ""
}

func (a *analysisCoordinator) Enqueue(id int, movie analyze.Movie, fingerprint string) analysisEntry {
	return a.enqueue(id, movie, fingerprint, false)
}

// ForceEnqueue bypasses backoff windows and schedules analysis immediately.
func (a *analysisCoordinator) ForceEnqueue(id int, movie analyze.Movie, fingerprint string) analysisEntry {
	return a.enqueue(id, movie, fingerprint, true)
}

func (a *analysisCoordinator) enqueue(id int, movie analyze.Movie, fingerprint string, force bool) analysisEntry {
	if a == nil {
		return analysisEntry{}
	}
	a.mu.Lock()
	entry, ok := a.entries[id]
	if !ok {
		entry = &analysisEntry{}
		a.entries[id] = entry
	}

	now := time.Now()
	if !force {
		if entry.Pending {
			snapshot := *entry
			a.mu.Unlock()
			return snapshot
		}

		if !entry.RetryAt.IsZero() && entry.RetryAt.After(now) {
			snapshot := *entry
			a.mu.Unlock()
			return snapshot
		}

		if entry.Complete && entry.RetryAt.IsZero() {
			snapshot := *entry
			a.mu.Unlock()
			return snapshot
		}
	}

	entry.Pending = true
	entry.Complete = false
	entry.LastError = ""
	entry.Result = analyze.Result{}
	entry.Updated = now
	entry.RetryAt = time.Time{}
	entry.Attempts++
	entry.Fingerprint = fingerprint

	job := analysisJob{id: id, movie: movie}
	select {
	case a.jobs <- job:
	default:
		go func() { a.jobs <- job }()
	}

	snapshot := *entry
	a.notifyLocked()
	a.mu.Unlock()
	return snapshot
}

func (a *analysisCoordinator) Snapshot(ids []int) (map[int]analysisEntry, int) {
	out := make(map[int]analysisEntry, len(ids))
	if a == nil {
		return out, 0
	}

	a.mu.RLock()
	defer a.mu.RUnlock()

	complete := 0
	for _, id := range ids {
		if entry, ok := a.entries[id]; ok {
			out[id] = *entry
			if entry.Complete {
				complete++
			}
		}
	}
	return out, complete
}

func (a *analysisCoordinator) QueueDepth() int {
	if a == nil {
		return 0
	}
	return len(a.jobs)
}

func (a *analysisCoordinator) EstimateRemaining(backlog int) time.Duration {
	if a == nil || backlog <= 0 {
		return 0
	}

	a.mu.RLock()
	avg := a.avgDuration
	samples := a.durationSamples
	a.mu.RUnlock()

	if avg <= 0 || samples == 0 {
		avg = analysisEstimateFallback
	}
	if avg < analysisRateWindow {
		avg = analysisRateWindow
	}

	return time.Duration(backlog) * avg
}

func (a *analysisCoordinator) EnsureEntry(id int) analysisEntry {
	if a == nil {
		return analysisEntry{}
	}
	a.mu.Lock()
	entry, ok := a.entries[id]
	if !ok {
		entry = &analysisEntry{}
		a.entries[id] = entry
	}
	snapshot := *entry
	a.mu.Unlock()
	return snapshot
}

func (a *analysisCoordinator) Reset() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.entries = make(map[int]*analysisEntry)
	a.avgDuration = 0
	a.durationSamples = 0
	a.notifyLocked()
	store := a.store
	a.mu.Unlock()

	if store != nil {
		if err := store.Delete(); err != nil {
			log.Printf("httpserver: remove analysis cache: %v", err)
		}
	}
}

func (a *analysisCoordinator) UpdateConfig(cfg config.Config) {
	if a == nil {
		return
	}

	sig := configSignature(cfg)
	a.mu.Lock()
	if a.config == "" {
		a.config = sig
		snapshot := a.persistLocked()
		a.notifyLocked()
		store := a.store
		a.mu.Unlock()
		if store != nil && snapshot != nil {
			if err := store.Save(snapshot); err != nil {
				log.Printf("httpserver: persist analysis cache: %v", err)
			}
		}
		return
	}
	if a.config == sig {
		a.notifyLocked()
		a.mu.Unlock()
		return
	}

	a.entries = make(map[int]*analysisEntry)
	a.avgDuration = 0
	a.durationSamples = 0
	a.config = sig
	a.notifyLocked()
	store := a.store
	a.mu.Unlock()

	if store != nil {
		if err := store.Delete(); err != nil {
			log.Printf("httpserver: remove analysis cache: %v", err)
		}
	}
}

func (a *analysisCoordinator) bootstrap(cfg config.Config) {
	if a == nil {
		return
	}
	sig := configSignature(cfg)
	if a.store == nil {
		a.config = sig
		return
	}

	persisted, err := a.store.Load()
	if err != nil {
		log.Printf("httpserver: load analysis cache: %v", err)
		if err := a.store.Delete(); err != nil {
			log.Printf("httpserver: remove analysis cache: %v", err)
		}
		a.config = sig
		a.notifyLocked()
		return
	}

	if persisted == nil {
		a.config = sig
		a.notifyLocked()
		return
	}

	if persisted.Version != 0 && persisted.Version != analysisStoreVersion {
		log.Printf("httpserver: incompatible analysis cache version %d, expected %d", persisted.Version, analysisStoreVersion)
		if err := a.store.Delete(); err != nil {
			log.Printf("httpserver: remove analysis cache: %v", err)
		}
		a.config = sig
		a.notifyLocked()
		return
	}

	if persisted.ConfigSignature != "" && persisted.ConfigSignature != sig {
		if len(persisted.Entries) > 0 {
			log.Printf("httpserver: discarding %d cached analysis entries due to configuration change", len(persisted.Entries))
		}
		if err := a.store.Delete(); err != nil {
			log.Printf("httpserver: remove analysis cache: %v", err)
		}
		a.config = sig
		a.notifyLocked()
		return
	}

	for key, entry := range persisted.Entries {
		id, err := strconv.Atoi(key)
		if err != nil {
			log.Printf("httpserver: invalid analysis cache key %q: %v", key, err)
			continue
		}
		snapshot := entry
		// Any in-flight jobs were lost during restart. Clear pending state so
		// the library sync can reschedule the analysis work.
		snapshot.Pending = false
		a.entries[id] = &snapshot
	}

	if persisted.ConfigSignature != "" {
		a.config = persisted.ConfigSignature
		a.notifyLocked()
		return
	}

	a.config = sig
	a.notifyLocked()
}

func (a *analysisCoordinator) persistLocked() *persistedAnalysis {
	if a == nil || a.store == nil {
		return nil
	}

	snapshot := &persistedAnalysis{
		Version:         analysisStoreVersion,
		ConfigSignature: a.config,
		Entries:         make(map[string]analysisEntry, len(a.entries)),
	}

	for id, entry := range a.entries {
		if entry == nil {
			continue
		}
		snapshot.Entries[strconv.Itoa(id)] = *entry
	}

	return snapshot
}

func (a *analysisCoordinator) Subscribe() chan struct{} {
	if a == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	ch := make(chan struct{}, 1)
	a.mu.Lock()
	a.listeners[ch] = struct{}{}
	a.mu.Unlock()
	return ch
}

func (a *analysisCoordinator) Unsubscribe(ch chan struct{}) {
	if a == nil || ch == nil {
		return
	}
	a.mu.Lock()
	if _, ok := a.listeners[ch]; ok {
		delete(a.listeners, ch)
		close(ch)
	}
	a.mu.Unlock()
}

func (a *analysisCoordinator) Notify() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.notifyLocked()
	a.mu.Unlock()
}

func (a *analysisCoordinator) notifyLocked() {
	if len(a.listeners) == 0 {
		return
	}
	for ch := range a.listeners {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
