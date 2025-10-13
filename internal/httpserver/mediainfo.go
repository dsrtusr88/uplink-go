package httpserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dsrtusr88/uplink-go/internal/mediainfo"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

const mediaInfoErrorCacheTTL = 5 * time.Minute

type mediaInfoCacheEntry struct {
	info    radarr.MediaInfo
	err     error
	fetched time.Time
}

type mediaInfoScanSummary struct {
	RunnerAvailable bool
	Attempted       bool
	Successes       int
	Failures        map[int]error
	Pending         map[int]struct{}
}

type mediaInfoJob struct {
	movie radarr.Movie
	path  string
}

var errMediaInfoQueueFull = errors.New("mediainfo scan queue full")

var inspectMediaInfo = func(runner *mediainfo.Runner, ctx context.Context, path string) (radarr.MediaInfo, error) {
	return runner.Inspect(ctx, path)
}

func (s *Server) startMediaInfoWorkers() {
	if s == nil {
		return
	}
	s.mediaInfoQueueMu.Lock()
	queue := s.mediaInfoQueue
	s.mediaInfoQueueMu.Unlock()
	if queue == nil {
		return
	}
	ctx := s.syncCtx
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncWG.Add(1)
	go func() {
		defer s.syncWG.Done()
		s.mediaInfoWorker(ctx)
	}()
}

func (s *Server) mediaInfoWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-s.mediaInfoQueue:
			if !ok {
				return
			}
			s.processMediaInfoJob(job)
		}
	}
}

func (s *Server) processMediaInfoJob(job mediaInfoJob) {
	if s == nil {
		return
	}
	fileID := job.movie.MovieFile.ID
	defer s.finishMediaInfoJob(fileID, job.movie.ID)
	if fileID == 0 {
		return
	}
	if strings.TrimSpace(job.path) == "" {
		return
	}
	_, _ = s.lookupMediaInfoWithPath(context.Background(), job.movie, job.path)
}

func (s *Server) finishMediaInfoJob(fileID, movieID int) {
	if s == nil || fileID == 0 {
		return
	}
	s.mediaInfoQueueMu.Lock()
	if s.mediaInfoInFlight != nil {
		delete(s.mediaInfoInFlight, fileID)
	}
	if s.mediaInfoPending != nil && movieID > 0 {
		delete(s.mediaInfoPending, movieID)
	}
	s.mediaInfoQueueMu.Unlock()
}

func (s *Server) enqueueMediaInfoScan(movie radarr.Movie, path string) bool {
	if s == nil {
		return false
	}
	fileID := movie.MovieFile.ID
	if fileID == 0 {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	s.mediaInfoQueueMu.Lock()
	queue := s.mediaInfoQueue
	if queue == nil {
		s.mediaInfoQueueMu.Unlock()
		return false
	}
	if s.mediaInfoInFlight == nil {
		s.mediaInfoInFlight = make(map[int]struct{})
	}
	if s.mediaInfoPending == nil {
		s.mediaInfoPending = make(map[int]struct{})
	}
	if _, exists := s.mediaInfoInFlight[fileID]; exists {
		s.mediaInfoPending[movie.ID] = struct{}{}
		s.mediaInfoQueueMu.Unlock()
		return true
	}
	s.mediaInfoInFlight[fileID] = struct{}{}
	s.mediaInfoPending[movie.ID] = struct{}{}
	s.mediaInfoQueueMu.Unlock()

	job := mediaInfoJob{movie: movie, path: path}
	select {
	case queue <- job:
		return true
	default:
		s.mediaInfoQueueMu.Lock()
		if s.mediaInfoInFlight != nil {
			delete(s.mediaInfoInFlight, fileID)
		}
		if s.mediaInfoPending != nil {
			delete(s.mediaInfoPending, movie.ID)
		}
		s.mediaInfoQueueMu.Unlock()
		return false
	}
}

func (s *Server) mediaInfoRunner() *mediainfo.Runner {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mi
}

func (s *Server) mediaInfoPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return ""
	}
	return strings.TrimSpace(s.cfg.MediaInfoPath)
}

func (s *Server) mediaRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cfg == nil {
		return ""
	}
	return strings.TrimSpace(s.cfg.MediaRoot)
}

func (s *Server) mediaInfoStatus() (bool, string) {
	if s.mediaInfoRunner() == nil {
		path := s.mediaInfoPath()
		if path != "" {
			return false, fmt.Sprintf("MediaInfo binary %q not found. Update the path in Settings.", path)
		}
		return false, "MediaInfo CLI unavailable. Install MediaInfo or set the binary path in Settings."
	}

	root := s.mediaRoot()
	if root == "" {
		return false, "Set the library root path in Settings so MediaInfo can resolve files."
	}

	fi, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, fmt.Sprintf("Library root %q is not accessible inside the container.", root)
		}
		return false, fmt.Sprintf("Unable to access library root %q: %v", root, err)
	}
	if !fi.IsDir() {
		return false, fmt.Sprintf("Library root %q is not a directory.", root)
	}

	return true, fmt.Sprintf("MediaInfo CLI configured. Library root %q is accessible.", root)
}

func (s *Server) populateMediaInfos(ctx context.Context, movies []radarr.Movie, queueMissing bool) mediaInfoScanSummary {
	summary := mediaInfoScanSummary{}
	runner := s.mediaInfoRunner()
	summary.RunnerAvailable = runner != nil
	if len(movies) == 0 {
		return summary
	}
	if ctx == nil {
		ctx = context.Background()
	}

	pendingSnapshot := s.mediaInfoPendingSnapshot()
	if len(pendingSnapshot) > 0 {
		summary.Pending = pendingSnapshot
	}

	if runner == nil {
		return summary
	}

	for i := range movies {
		movie := &movies[i]
		if !movie.HasFile || movie.MovieFile.ID == 0 {
			continue
		}
		if !needsMediaInfoScan(movie.MovieFile) {
			continue
		}
		attempted := false
		path, err := s.resolveMediaPath(*movie)
		if err != nil {
			attempted = true
			if summary.Failures == nil {
				summary.Failures = make(map[int]error)
			}
			summary.Failures[movie.ID] = err
			summary.Attempted = summary.Attempted || attempted
			continue
		}

		key := mediaInfoCacheKey(movie.MovieFile, path)
		if info, cachedErr, ok := s.cachedMediaInfo(key); ok {
			attempted = true
			if cachedErr != nil {
				if summary.Failures == nil {
					summary.Failures = make(map[int]error)
				}
				summary.Failures[movie.ID] = cachedErr
				summary.Attempted = summary.Attempted || attempted
				continue
			}
			summary.Successes++
			movie.MovieFile.MediaInfo = mergeMediaInfo(info, movie.MovieFile.MediaInfo)
			summary.Attempted = summary.Attempted || attempted
			continue
		}

		if !queueMissing {
			summary.Attempted = summary.Attempted || attempted
			continue
		}

		attempted = true
		if s.enqueueMediaInfoScan(*movie, path) {
			if summary.Pending == nil {
				summary.Pending = make(map[int]struct{})
			}
			summary.Pending[movie.ID] = struct{}{}
			summary.Attempted = summary.Attempted || attempted
			continue
		}

		if summary.Failures == nil {
			summary.Failures = make(map[int]error)
		}
		summary.Failures[movie.ID] = errMediaInfoQueueFull
		summary.Attempted = summary.Attempted || attempted
	}

	return summary
}

func (s *Server) mediaInfoPendingSnapshot() map[int]struct{} {
	s.mediaInfoQueueMu.Lock()
	defer s.mediaInfoQueueMu.Unlock()
	if len(s.mediaInfoPending) == 0 {
		return nil
	}
	snapshot := make(map[int]struct{}, len(s.mediaInfoPending))
	for id := range s.mediaInfoPending {
		snapshot[id] = struct{}{}
	}
	return snapshot
}

func (s *Server) lookupMediaInfo(ctx context.Context, movie radarr.Movie) (radarr.MediaInfo, error) {
	return s.lookupMediaInfoWithPath(ctx, movie, "")
}

func (s *Server) lookupMediaInfoWithPath(ctx context.Context, movie radarr.Movie, path string) (radarr.MediaInfo, error) {
	runner := s.mediaInfoRunner()
	if runner == nil {
		return radarr.MediaInfo{}, errors.New("mediainfo runner unavailable")
	}
	file := movie.MovieFile
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = s.resolveMediaPath(movie)
		if err != nil {
			return radarr.MediaInfo{}, err
		}
	}
	key := mediaInfoCacheKey(file, path)
	if info, cachedErr, ok := s.cachedMediaInfo(key); ok {
		if cachedErr != nil {
			return radarr.MediaInfo{}, cachedErr
		}
		return info, nil
	}
	scanCtx := ctx
	if scanCtx == nil {
		scanCtx = context.Background()
	} else {
		scanCtx = context.WithoutCancel(scanCtx)
	}
	info, runErr := inspectMediaInfo(runner, scanCtx, path)
	s.storeMediaInfoCache(key, info, runErr)
	return info, runErr
}

func (s *Server) cachedMediaInfo(key string) (radarr.MediaInfo, error, bool) {
	s.mediaInfoCacheMu.Lock()
	defer s.mediaInfoCacheMu.Unlock()
	if s.mediaInfoCache == nil {
		return radarr.MediaInfo{}, nil, false
	}
	entry, ok := s.mediaInfoCache[key]
	if !ok {
		return radarr.MediaInfo{}, nil, false
	}
	if entry.err != nil {
		if time.Since(entry.fetched) > mediaInfoErrorCacheTTL {
			delete(s.mediaInfoCache, key)
			return radarr.MediaInfo{}, nil, false
		}
		return radarr.MediaInfo{}, entry.err, true
	}
	return entry.info, nil, true
}

func (s *Server) storeMediaInfoCache(key string, info radarr.MediaInfo, err error) {
	s.mediaInfoCacheMu.Lock()
	if s.mediaInfoCache == nil {
		s.mediaInfoCache = make(map[string]mediaInfoCacheEntry)
	}
	s.mediaInfoCache[key] = mediaInfoCacheEntry{info: info, err: err, fetched: time.Now()}
	s.mediaInfoCacheMu.Unlock()
}

func (s *Server) resolveMediaPath(movie radarr.Movie) (string, error) {
	candidates := s.mediaPathCandidates(movie)
	if len(candidates) == 0 {
		return "", errors.New("no media path candidates")
	}
	var problems []string
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		fi, err := os.Stat(candidate)
		if err == nil {
			if fi.IsDir() {
				problems = append(problems, fmt.Sprintf("%s: is a directory", candidate))
				continue
			}
			return candidate, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			problems = append(problems, fmt.Sprintf("%s: not found", candidate))
			continue
		}
		problems = append(problems, fmt.Sprintf("%s: %v", candidate, err))
	}
	if len(problems) == 0 {
		return "", errors.New("media file not accessible")
	}
	return "", fmt.Errorf("media file not accessible: %s", strings.Join(problems, "; "))
}

func (s *Server) mediaPathCandidates(movie radarr.Movie) []string {
	file := movie.MovieFile
	var candidates []string
	seen := make(map[string]struct{})
	addCandidate := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if _, exists := seen[p]; exists {
			return
		}
		seen[p] = struct{}{}
		candidates = append(candidates, p)
	}

	if rel := strings.TrimSpace(file.RelativePath); rel != "" {
		cleaned := normalizeRelativePath(rel)
		if cleaned != "" {
			if root := strings.TrimSpace(s.mediaRoot()); root != "" {
				if candidate := normalizeAbsolutePath(filepath.Join(root, cleaned)); candidate != "" {
					addCandidate(candidate)
				}
			}
			if moviePath := normalizeAbsolutePath(movie.Path); moviePath != "" {
				if candidate := normalizeAbsolutePath(filepath.Join(moviePath, cleaned)); candidate != "" {
					addCandidate(candidate)
				}
			}
		}
	}
	if abs := normalizeAbsolutePath(file.Path); abs != "" {
		addCandidate(abs)
	}
	return candidates
}

func normalizeRelativePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", string(os.PathSeparator))
	p = strings.ReplaceAll(p, "/", string(os.PathSeparator))
	p = filepath.Clean(p)
	p = strings.TrimLeft(p, string(os.PathSeparator))
	return p
}

func normalizeAbsolutePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", string(os.PathSeparator))
	return filepath.Clean(p)
}

func mediaInfoCacheKey(file radarr.MovieFile, path string) string {
	parts := []string{}
	if file.ID > 0 {
		parts = append(parts, strconv.Itoa(file.ID))
	}
	if file.Size > 0 {
		parts = append(parts, strconv.FormatInt(file.Size, 10))
	}
	if rel := strings.TrimSpace(file.RelativePath); rel != "" {
		parts = append(parts, rel)
	}
	if path != "" {
		parts = append(parts, path)
	}
	return strings.Join(parts, "|")
}

func mergeMediaInfo(primary, fallback radarr.MediaInfo) radarr.MediaInfo {
	merged := fallback
	if primary.Container != "" {
		merged.Container = primary.Container
	}
	if primary.VideoCodec != "" {
		merged.VideoCodec = primary.VideoCodec
	}
	if primary.VideoDynamicRange != "" {
		merged.VideoDynamicRange = primary.VideoDynamicRange
	}
	if primary.VideoDynamicRangeType != "" {
		merged.VideoDynamicRangeType = primary.VideoDynamicRangeType
	}
	if primary.VideoBitDepth > 0 {
		merged.VideoBitDepth = primary.VideoBitDepth
	}
	if primary.VideoBitrate > 0 {
		merged.VideoBitrate = primary.VideoBitrate
	}
	if primary.VideoFps > 0 {
		merged.VideoFps = primary.VideoFps
	}
	if primary.Width > 0 {
		merged.Width = primary.Width
	}
	if primary.Height > 0 {
		merged.Height = primary.Height
	}
	if primary.Resolution != "" {
		merged.Resolution = primary.Resolution
	}
	if primary.RunTime != "" {
		merged.RunTime = primary.RunTime
	}
	if primary.ScanType != "" {
		merged.ScanType = primary.ScanType
	}
	if primary.AudioFormat != "" {
		merged.AudioFormat = primary.AudioFormat
	}
	if primary.AudioCodec != "" {
		merged.AudioCodec = primary.AudioCodec
	}
	if primary.AudioBitrate > 0 {
		merged.AudioBitrate = primary.AudioBitrate
	}
	if primary.AudioChannels > 0 {
		merged.AudioChannels = primary.AudioChannels
	}
	if primary.AudioStreamCount > 0 {
		merged.AudioStreamCount = primary.AudioStreamCount
	}
	if strings.TrimSpace(primary.AudioLanguages) != "" {
		merged.AudioLanguages = primary.AudioLanguages
	}
	if strings.TrimSpace(primary.Subtitles) != "" {
		merged.Subtitles = primary.Subtitles
	}
	return merged
}

func needsMediaInfoScan(file radarr.MovieFile) bool {
	if file.ID == 0 {
		return false
	}

	hasResolution := file.Quality.Quality.Resolution > 0 || file.MediaInfo.Height > 0 || file.MediaInfo.Width > 0
	hasLanguages := len(file.Languages) > 0 || strings.TrimSpace(file.MediaInfo.AudioLanguages) != ""

	if hasResolution && hasLanguages {
		return false
	}

	return true
}
