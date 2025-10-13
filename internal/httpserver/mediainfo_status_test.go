package httpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/mediainfo"
)

func TestMediaInfoStatus(t *testing.T) {
	t.Run("runner missing without path", func(t *testing.T) {
		srv := &Server{}
		ready, msg := srv.mediaInfoStatus()
		if ready {
			t.Fatalf("expected unavailable when runner missing")
		}
		if !strings.Contains(msg, "MediaInfo CLI unavailable") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("runner missing with configured path", func(t *testing.T) {
		srv := &Server{cfg: &config.Config{MediaInfoPath: "/opt/mediainfo"}}
		ready, msg := srv.mediaInfoStatus()
		if ready {
			t.Fatalf("expected unavailable when runner missing")
		}
		if !strings.Contains(msg, "MediaInfo binary \"/opt/mediainfo\" not found") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("runner ready requires media root", func(t *testing.T) {
		srv := &Server{cfg: &config.Config{}, mi: &mediainfo.Runner{}}
		ready, msg := srv.mediaInfoStatus()
		if ready {
			t.Fatalf("expected unavailable when media root missing")
		}
		if !strings.Contains(msg, "Set the library root path") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("runner ready missing media root", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "missing")
		srv := &Server{cfg: &config.Config{MediaRoot: root}, mi: &mediainfo.Runner{}}
		ready, msg := srv.mediaInfoStatus()
		if ready {
			t.Fatalf("expected unavailable when media root missing")
		}
		if !strings.Contains(msg, "not accessible inside the container") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("runner ready media root not directory", func(t *testing.T) {
		rootFile := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(rootFile, []byte("dummy"), 0o644); err != nil {
			t.Fatalf("write temp file: %v", err)
		}
		srv := &Server{cfg: &config.Config{MediaRoot: rootFile}, mi: &mediainfo.Runner{}}
		ready, msg := srv.mediaInfoStatus()
		if ready {
			t.Fatalf("expected unavailable when media root not directory")
		}
		if !strings.Contains(msg, "not a directory") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})

	t.Run("runner ready media root accessible", func(t *testing.T) {
		root := t.TempDir()
		srv := &Server{cfg: &config.Config{MediaRoot: root}, mi: &mediainfo.Runner{}}
		ready, msg := srv.mediaInfoStatus()
		if !ready {
			t.Fatalf("expected available status when runner configured")
		}
		if !strings.Contains(msg, "MediaInfo CLI configured") {
			t.Fatalf("unexpected message: %q", msg)
		}
	})
}
