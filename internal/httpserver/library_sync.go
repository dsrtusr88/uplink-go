package httpserver

import (
	"context"
	"log"
	"time"
)

const (
	librarySyncInterval       = 45 * time.Second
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
	if s == nil {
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
	_, hidden := filterRadarrMovies(movies, cfg)
	if hidden > 0 {
		log.Printf("httpserver: library sync skipped %d filtered movie(s)", hidden)
	}
}
