package uploadassistant

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// JobStatus represents the current state of an Upload Assistant job.
type JobStatus string

const (
	JobStatusRunning   JobStatus = "running"
	JobStatusSucceeded JobStatus = "succeeded"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCanceled  JobStatus = "canceled"
)

// JobEvent captures output or status changes emitted by a job.
type JobEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"`
	Message   string    `json:"message"`
	Status    JobStatus `json:"status,omitempty"`
}

// JobSnapshot summarises a job for list views.
type JobSnapshot struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Started   time.Time `json:"started"`
	Status    JobStatus `json:"status"`
	ExitError string    `json:"exitError,omitempty"`
}

// Runner coordinates Upload Assistant invocations.
type Runner struct {
	mu       sync.Mutex
	settings Settings
	jobs     map[string]*Job
	nextID   uint64
}

// NewRunner constructs an Upload Assistant runner.
func NewRunner() *Runner {
	return &Runner{jobs: make(map[string]*Job)}
}

// Configure updates the runner settings. When enabled, the Upload Assistant tree is prepared immediately.
func (r *Runner) Configure(settings Settings) error {
	if r == nil {
		return errors.New("runner is nil")
	}
	if settings.Enabled {
		if err := settings.Prepare(); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.settings = settings
	r.mu.Unlock()
	return nil
}

// Jobs returns a snapshot of active jobs.
func (r *Runner) Jobs() []JobSnapshot {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	snapshots := make([]JobSnapshot, 0, len(r.jobs))
	for _, job := range r.jobs {
		snapshots = append(snapshots, job.Snapshot())
	}
	return snapshots
}

// Job returns the job associated with the provided identifier.
func (r *Runner) Job(id string) (*Job, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	return job, ok
}

// Start launches Upload Assistant for the given path.
func (r *Runner) Start(ctx context.Context, targetPath string, args []string) (*Job, error) {
	if r == nil {
		return nil, errors.New("runner is nil")
	}
	r.mu.Lock()
	settings := r.settings
	r.mu.Unlock()

	if !settings.Enabled {
		return nil, errors.New("upload assistant is disabled")
	}
	if strings.TrimSpace(targetPath) == "" {
		return nil, errors.New("target path is required")
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	id := fmt.Sprintf("ua-%d", atomic.AddUint64(&r.nextID, 1))

	jobCtx, cancel := context.WithCancel(ctx)
	job := &Job{
		id:      id,
		path:    targetPath,
		started: time.Now(),
		status:  JobStatusRunning,
		done:    make(chan struct{}),
		cancel:  cancel,
	}

	cmdArgs := append([]string{filepath.Join(settings.WorkDir, "upload.py"), targetPath}, args...)
	cmd := exec.CommandContext(jobCtx, settings.Python, cmdArgs...)
	cmd.Dir = settings.WorkDir
	cmd.Env = os.Environ()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	job.stdin = stdin
	job.cmd = cmd

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start upload assistant: %w", err)
	}

	go job.captureStream(stdout, "stdout")
	go job.captureStream(stderr, "stderr")

	r.mu.Lock()
	if r.jobs == nil {
		r.jobs = make(map[string]*Job)
	}
	r.jobs[id] = job
	r.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		status := JobStatusSucceeded
		if waitErr != nil {
			if errors.Is(waitErr, context.Canceled) || jobCtx.Err() != nil {
				status = JobStatusCanceled
			} else {
				status = JobStatusFailed
			}
		}
		job.finish(status, waitErr)
		cancel()

		r.mu.Lock()
		delete(r.jobs, id)
		r.mu.Unlock()
	}()

	return job, nil
}

// Job represents a single Upload Assistant invocation.
type Job struct {
	mu        sync.Mutex
	id        string
	path      string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	started   time.Time
	status    JobStatus
	exitErr   error
	done      chan struct{}
	cancel    context.CancelFunc
	logs      []JobEvent
	listeners map[chan JobEvent]struct{}
}

// ID returns the job identifier.
func (j *Job) ID() string {
	if j == nil {
		return ""
	}
	return j.id
}

// Snapshot returns a summary of the job state.
func (j *Job) Snapshot() JobSnapshot {
	if j == nil {
		return JobSnapshot{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	snapshot := JobSnapshot{
		ID:      j.id,
		Path:    j.path,
		Started: j.started,
		Status:  j.status,
	}
	if j.exitErr != nil {
		snapshot.ExitError = j.exitErr.Error()
	}
	return snapshot
}

// Subscribe returns a channel that receives job events. Call Unsubscribe when finished.
func (j *Job) Subscribe() chan JobEvent {
	ch := make(chan JobEvent, 32)
	if j == nil {
		close(ch)
		return ch
	}
	j.mu.Lock()
	for _, evt := range j.logs {
		ch <- evt
	}
	if j.status == JobStatusRunning {
		if j.listeners == nil {
			j.listeners = make(map[chan JobEvent]struct{})
		}
		j.listeners[ch] = struct{}{}
	} else {
		close(ch)
	}
	j.mu.Unlock()
	return ch
}

// Unsubscribe stops delivering events to the provided channel.
func (j *Job) Unsubscribe(ch chan JobEvent) {
	if j == nil || ch == nil {
		return
	}
	j.mu.Lock()
	if j.listeners != nil {
		if _, ok := j.listeners[ch]; ok {
			delete(j.listeners, ch)
			close(ch)
		}
	}
	j.mu.Unlock()
}

// Logs returns a copy of all recorded events.
func (j *Job) Logs() []JobEvent {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]JobEvent, len(j.logs))
	copy(out, j.logs)
	return out
}

// Status returns the job status.
func (j *Job) Status() JobStatus {
	if j == nil {
		return JobStatusFailed
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

// Done returns a channel that is closed when the job completes.
func (j *Job) Done() <-chan struct{} {
	if j == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return j.done
}

// Write sends interactive input to the job's stdin.
func (j *Job) Write(line string) error {
	if j == nil {
		return errors.New("job is nil")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.stdin == nil {
		return errors.New("stdin unavailable")
	}
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	_, err := io.WriteString(j.stdin, line)
	return err
}

func (j *Job) captureStream(reader io.Reader, stream string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	for scanner.Scan() {
		j.appendLog(JobEvent{
			Timestamp: time.Now(),
			Stream:    stream,
			Message:   scanner.Text(),
		})
	}
	if err := scanner.Err(); err != nil {
		j.appendLog(JobEvent{
			Timestamp: time.Now(),
			Stream:    stream,
			Message:   fmt.Sprintf("stream error: %v", err),
		})
	}
}

func (j *Job) appendLog(evt JobEvent) {
	j.mu.Lock()
	j.logs = append(j.logs, evt)
	listeners := make([]chan JobEvent, 0, len(j.listeners))
	for ch := range j.listeners {
		listeners = append(listeners, ch)
	}
	j.mu.Unlock()
	for _, ch := range listeners {
		select {
		case ch <- evt:
		default:
		}
	}
}

func (j *Job) finish(status JobStatus, err error) {
	j.mu.Lock()
	j.status = status
	j.exitErr = err
	if j.stdin != nil {
		_ = j.stdin.Close()
		j.stdin = nil
	}
	listeners := j.listeners
	j.mu.Unlock()

	evt := JobEvent{Timestamp: time.Now(), Stream: "status", Status: status}
	if err != nil {
		evt.Message = err.Error()
	} else {
		evt.Message = string(status)
	}
	j.appendLog(evt)

	if listeners != nil {
		for ch := range listeners {
			close(ch)
		}
	}
	j.mu.Lock()
	j.listeners = nil
	j.mu.Unlock()
	close(j.done)
}

// Cancel terminates the job if it is still running.
func (j *Job) Cancel() {
	if j == nil {
		return
	}
	j.mu.Lock()
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
