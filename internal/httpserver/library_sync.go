package httpserver

import (
	"context"
	"log"
	"time"
)

const (
	librarySyncInterval       = 45 * time.Second
	librarySyncBatchLimit     = 12
	librarySyncRequestTimeout = 45 * time.Second
)

func (s *Server) startLibrarySync() {
	if s == nil {
		return
	}
	ctx := s.syncCtx
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncWG.Add(1)
	go func() {
		defer s.syncWG.Done()
		s.librarySyncLoop(ctx)
	}()
}

func (s *Server) librarySyncLoop(ctx context.Context) {
	ticker := time.NewTicker(librarySyncInterval)
	defer ticker.Stop()

	for {
		s.queueLibraryWork(ctx, false)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) queueLibraryWork(ctx context.Context, force bool) {
	if s == nil || s.analysis == nil {
		return
	}
	if s.analyzer() == nil {
		return
	}

	if !force && s.isLibrarySyncPaused() {
		return
	}

	reqCtx, cancel := context.WithTimeout(ctx, librarySyncRequestTimeout)
	movies, stale, err := s.getRadarrMovies(reqCtx, force)
	cancel()
	if err != nil {
		friendly := friendlyRadarrError(err, librarySyncRequestTimeout)
		if friendly == "" {
			friendly = err.Error()
		}
		if !stale {
			log.Printf("httpserver: unable to sync library: %s (%v)", friendly, err)
			return
		}
		log.Printf("httpserver: library sync using cached Radarr data (%s) (%v)", friendly, err)
	}
	if len(movies) == 0 {
		return
	}

	cfg := s.configCopy()
	movies, hidden := filterRadarrMovies(movies, cfg)
	if len(movies) == 0 {
		if hidden > 0 {
			log.Printf("httpserver: library sync skipped %d filtered movie(s)", hidden)
		}
		return
	}

	ids := make([]int, 0, len(movies))
	for _, m := range movies {
		ids = append(ids, m.ID)
	}

	entryMap, _ := s.analysis.Snapshot(ids)
	now := time.Now()
	queued := 0

	for _, m := range movies {
		fingerprint := analysisFingerprint(m)
		entry, ok := entryMap[m.ID]
		if !ok {
			entry = s.analysis.EnsureEntry(m.ID)
			entryMap[m.ID] = entry
		}

		if entry.Fingerprint != fingerprint {
			entry = s.analysis.ForceEnqueue(m.ID, toAnalyzeMovie(m), fingerprint)
			entryMap[m.ID] = entry
			queued++
			if queued >= librarySyncBatchLimit {
				break
			}
			continue
		}

		if entry.Pending {
			continue
		}
		if entry.Complete && entry.RetryAt.IsZero() {
			continue
		}
		if !entry.RetryAt.IsZero() && entry.RetryAt.After(now) {
			continue
		}

		queuedEntry := s.analysis.Enqueue(m.ID, toAnalyzeMovie(m), fingerprint)
		entryMap[m.ID] = queuedEntry
		queued++
		if queued >= librarySyncBatchLimit {
			break
		}
	}

	if queued > 0 {
		log.Printf("httpserver: queued %d movie analyses", queued)
	}
}
