package httpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/mediainfo"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

func TestLookupMediaInfoIgnoresCanceledContext(t *testing.T) {
	srv := &Server{}
	srv.mi = &mediainfo.Runner{}

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "movie.mkv")
	if err := os.WriteFile(filePath, []byte("test"), 0o644); err != nil {
		t.Fatalf("write temp media file: %v", err)
	}

	movie := radarr.Movie{
		MovieFile: radarr.MovieFile{
			ID:   1,
			Path: filePath,
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	originalInspect := inspectMediaInfo
	inspectMediaInfo = func(runner *mediainfo.Runner, ctx context.Context, path string) (radarr.MediaInfo, error) {
		called = true
		if path != filePath {
			t.Fatalf("unexpected path: got %q want %q", path, filePath)
		}
		if ctx == nil {
			t.Fatalf("inspect context was nil")
		}
		if err := ctx.Err(); err != nil {
			t.Fatalf("inspect context should not be canceled: %v", err)
		}
		return radarr.MediaInfo{}, nil
	}
	t.Cleanup(func() { inspectMediaInfo = originalInspect })

	if _, err := srv.lookupMediaInfo(ctx, movie); err != nil {
		t.Fatalf("lookupMediaInfo returned error: %v", err)
	}
	if !called {
		t.Fatalf("inspectMediaInfo was not invoked")
	}
}
