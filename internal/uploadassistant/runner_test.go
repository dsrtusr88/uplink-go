package uploadassistant

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRunnerExecutesJob(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner test relies on sh")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "upload.py")
	contents := "#!/bin/sh\n" +
		"echo starting $2\n" +
		"sleep 0.1\n" +
		"echo done\n"
	if err := os.WriteFile(script, []byte(contents), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	settings := Settings{
		Enabled:  true,
		Python:   "/bin/sh",
		WorkDir:  dir,
		ConfigPy: "print('ok')",
	}
	runner := NewRunner()
	if err := runner.Configure(settings); err != nil {
		t.Fatalf("configure: %v", err)
	}

	job, err := runner.Start(context.Background(), "/library/movie.mkv", nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	events := job.Subscribe()
	defer job.Unsubscribe(events)

	select {
	case <-job.Done():
	case <-time.After(2 * time.Second):
		t.Fatalf("job did not complete")
	}

	logs := job.Logs()
	if len(logs) == 0 {
		t.Fatalf("expected logs to be captured")
	}
	if job.Status() != JobStatusSucceeded {
		t.Fatalf("expected success, got %s", job.Status())
	}

	found := false
	for _, evt := range logs {
		if evt.Stream == "stdout" && evt.Message == "done" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected stdout to contain done event, got %#v", logs)
	}
}
