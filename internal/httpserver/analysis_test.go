package httpserver

import (
	"context"
	"testing"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/config"
)

func TestAnalysisWaitForResumeResume(t *testing.T) {
	ac := newAnalysisCoordinator(4, config.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := &Server{
		analysis: ac,
		syncCtx:  ctx,
	}

	srv.setLibrarySyncPaused(true)

	done := make(chan bool, 1)
	go func() {
		done <- ac.waitForResume(srv)
	}()

	select {
	case <-time.After(50 * time.Millisecond):
	case result := <-done:
		t.Fatalf("waitForResume returned early: %v", result)
	}

	srv.setLibrarySyncPaused(false)

	select {
	case result := <-done:
		if !result {
			t.Fatalf("waitForResume returned false after resume")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("waitForResume did not return after resume")
	}
}

func TestAnalysisWaitForResumeCanceled(t *testing.T) {
	ac := newAnalysisCoordinator(4, config.Config{})
	ctx, cancel := context.WithCancel(context.Background())

	srv := &Server{
		analysis: ac,
		syncCtx:  ctx,
	}

	srv.setLibrarySyncPaused(true)

	done := make(chan bool, 1)
	go func() {
		done <- ac.waitForResume(srv)
	}()

	cancel()

	select {
	case result := <-done:
		if result {
			t.Fatalf("waitForResume returned true after cancellation")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("waitForResume did not return after cancellation")
	}
}
