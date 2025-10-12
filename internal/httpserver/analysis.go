package httpserver

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/analyze"
)

type analysisJob struct {
	id    int
	movie analyze.Movie
}

type analysisEntry struct {
	Pending   bool
	Complete  bool
	Result    analyze.Result
	LastError string
	Updated   time.Time
}

type analysisCoordinator struct {
	mu      sync.RWMutex
	jobs    chan analysisJob
	entries map[int]*analysisEntry
	once    sync.Once
}

func newAnalysisCoordinator(buffer int) *analysisCoordinator {
	if buffer <= 0 {
		buffer = 64
	}
	return &analysisCoordinator{
		jobs:    make(chan analysisJob, buffer),
		entries: make(map[int]*analysisEntry),
	}
}

func (a *analysisCoordinator) Start(s *Server) {
	if a == nil || s == nil {
		return
	}
	a.once.Do(func() {
		go a.worker(s)
	})
}

func (a *analysisCoordinator) worker(s *Server) {
	limiter := time.NewTicker(500 * time.Millisecond)
	defer limiter.Stop()
	for job := range a.jobs {
		<-limiter.C

		analyzer := s.analyzer()
		if analyzer == nil {
			res := analyze.Result{
				Warnings: []string{"metadata service not configured"},
			}
			a.complete(job.id, res, errors.New("metadata service not configured"))
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		res := analyzer.Analyze(ctx, job.movie)
		cancel()
		a.complete(job.id, res, nil)
	}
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
	entry.Complete = true
	entry.Result = res
	if err != nil {
		entry.LastError = err.Error()
		if !containsWarning(res.Warnings, entry.LastError) {
			entry.Result.Warnings = append(entry.Result.Warnings, entry.LastError)
		}
	} else {
		entry.LastError = ""
	}
	entry.Updated = time.Now()
	a.mu.Unlock()
}

func containsWarning(warnings []string, needle string) bool {
	for _, w := range warnings {
		if w == needle {
			return true
		}
	}
	return false
}

func (a *analysisCoordinator) Enqueue(id int, movie analyze.Movie) analysisEntry {
	if a == nil {
		return analysisEntry{}
	}
	a.mu.Lock()
	entry, ok := a.entries[id]
	if !ok {
		entry = &analysisEntry{}
		a.entries[id] = entry
	}

	if entry.Pending || entry.Complete {
		snapshot := *entry
		a.mu.Unlock()
		return snapshot
	}

	entry.Pending = true
	entry.Complete = false
	entry.LastError = ""
	entry.Result = analyze.Result{}
	entry.Updated = time.Now()

	job := analysisJob{id: id, movie: movie}
	select {
	case a.jobs <- job:
	default:
		go func() { a.jobs <- job }()
	}

	snapshot := *entry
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

func (a *analysisCoordinator) Reset() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.entries = make(map[int]*analysisEntry)
	a.mu.Unlock()
}
