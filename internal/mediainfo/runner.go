package mediainfo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

const defaultTimeout = 2 * time.Minute

// Runner executes the MediaInfo CLI and parses its output into Radarr-compatible metadata.
type Runner struct {
	cli     string
	timeout time.Duration
}

// NewRunner locates the MediaInfo CLI binary. When path is empty, it resolves the
// binary from PATH.
func NewRunner(path string) (*Runner, error) {
	exe := strings.TrimSpace(path)
	if exe != "" {
		resolved, err := exec.LookPath(exe)
		if err != nil {
			return nil, fmt.Errorf("mediainfo binary %q not found", exe)
		}
		return &Runner{cli: resolved, timeout: defaultTimeout}, nil
	}

	resolved, err := exec.LookPath("mediainfo")
	if err != nil {
		return nil, fmt.Errorf("mediainfo binary not found; configure MEDIAINFO_PATH or install mediainfo")
	}
	return &Runner{cli: resolved, timeout: defaultTimeout}, nil
}

// Inspect runs MediaInfo against the provided file path and returns parsed metadata.
func (r *Runner) Inspect(ctx context.Context, filePath string) (radarr.MediaInfo, error) {
	if r == nil {
		return radarr.MediaInfo{}, errors.New("mediainfo runner is nil")
	}
	if strings.TrimSpace(filePath) == "" {
		return radarr.MediaInfo{}, errors.New("media file path is empty")
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if r.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, r.cli, "--Output=JSON", filePath)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return radarr.MediaInfo{}, fmt.Errorf("mediainfo timed out for %s", filePath)
		}
		if exitErr := new(exec.ExitError); errors.As(err, &exitErr) {
			return radarr.MediaInfo{}, fmt.Errorf("mediainfo failed for %s: %s", filePath, strings.TrimSpace(stderr.String()))
		}
		return radarr.MediaInfo{}, fmt.Errorf("mediainfo execution failed for %s: %w", filePath, err)
	}

	info, err := parseMediaInfoJSON(stdout.Bytes())
	if err != nil {
		return radarr.MediaInfo{}, fmt.Errorf("parse mediainfo output for %s: %w", filePath, err)
	}
	return info, nil
}

type mediaInfoJSON struct {
	Media struct {
		Tracks []mediaInfoTrack `json:"track"`
	} `json:"media"`
}

type mediaInfoTrack struct {
	Type                   string `json:"@type"`
	Format                 string `json:"Format"`
	FormatString           string `json:"Format/String"`
	FormatCommercial       string `json:"Format_Commercial"`
	FormatCommercialIfAny  string `json:"Format_Commercial_IfAny"`
	CodecID                string `json:"CodecID"`
	BitRate                string `json:"BitRate"`
	OverallBitRate         string `json:"OverallBitRate"`
	Width                  string `json:"Width"`
	Height                 string `json:"Height"`
	FrameRate              string `json:"FrameRate"`
	BitDepth               string `json:"BitDepth"`
	Duration               string `json:"Duration"`
	DurationString         string `json:"Duration/String"`
	DurationString1        string `json:"Duration/String1"`
	DurationString3        string `json:"Duration/String3"`
	DurationString5        string `json:"Duration/String5"`
	ScanType               string `json:"ScanType"`
	Standard               string `json:"Standard"`
	HDRFormat              string `json:"HDR_Format"`
	HDRFormatCompatibility string `json:"HDR_Format_Compatibility"`
	Language               string `json:"Language"`
	LanguageString         string `json:"Language/String"`
	Channels               string `json:"Channel(s)"`
	ChannelsOriginal       string `json:"Channel(s)_Original"`
	SamplesPerFrame        string `json:"SamplesPerFrame"`
	ChannelPositions       string `json:"ChannelPositions"`
	ChannelLayout          string `json:"ChannelLayout"`
}

func parseMediaInfoJSON(data []byte) (radarr.MediaInfo, error) {
	var payload mediaInfoJSON
	if err := json.Unmarshal(bytes.TrimSpace(data), &payload); err != nil {
		return radarr.MediaInfo{}, err
	}
	if len(payload.Media.Tracks) == 0 {
		return radarr.MediaInfo{}, errors.New("no tracks returned")
	}

	var generalTrack mediaInfoTrack
	var videoTrack mediaInfoTrack
	var audioTracks []mediaInfoTrack
	var textTracks []mediaInfoTrack

	for _, track := range payload.Media.Tracks {
		switch strings.ToLower(strings.TrimSpace(track.Type)) {
		case "general":
			generalTrack = track
		case "video":
			if videoTrack.Type == "" {
				videoTrack = track
			}
		case "audio":
			audioTracks = append(audioTracks, track)
		case "text", "menu", "subtitle":
			textTracks = append(textTracks, track)
		}
	}

	info := radarr.MediaInfo{}

	info.Container = firstNonEmpty(generalTrack.FormatCommercialIfAny, generalTrack.FormatCommercial, generalTrack.FormatString, generalTrack.Format)
	info.VideoCodec = firstNonEmpty(videoTrack.FormatCommercialIfAny, videoTrack.FormatCommercial, videoTrack.FormatString, videoTrack.Format, videoTrack.CodecID)
	info.VideoDynamicRange = strings.TrimSpace(videoTrack.HDRFormat)
	info.VideoDynamicRangeType = strings.TrimSpace(videoTrack.HDRFormatCompatibility)
	info.VideoBitDepth = parseInt(videoTrack.BitDepth)
	info.VideoBitrate = parseBitrate(firstNonEmpty(videoTrack.BitRate, generalTrack.OverallBitRate))
	info.VideoFps = parseFloat(videoTrack.FrameRate)
	info.Width = parseInt(videoTrack.Width)
	info.Height = parseInt(videoTrack.Height)
	if info.Height > 0 {
		info.Resolution = fmt.Sprintf("%dp", info.Height)
	} else {
		info.Resolution = strings.TrimSpace(videoTrack.Standard)
	}
	info.RunTime = firstNonEmpty(generalTrack.DurationString3, generalTrack.DurationString1, generalTrack.DurationString, generalTrack.Duration)
	info.ScanType = strings.TrimSpace(videoTrack.ScanType)

	if len(audioTracks) > 0 {
		primaryAudio := audioTracks[0]
		info.AudioFormat = firstNonEmpty(primaryAudio.FormatCommercialIfAny, primaryAudio.FormatCommercial, primaryAudio.FormatString, primaryAudio.Format)
		info.AudioCodec = firstNonEmpty(primaryAudio.FormatCommercialIfAny, primaryAudio.FormatCommercial, primaryAudio.FormatString, primaryAudio.Format)
		info.AudioBitrate = parseBitrate(primaryAudio.BitRate)
		info.AudioChannels = parseFloat(firstNonEmpty(primaryAudio.Channels, primaryAudio.ChannelsOriginal))
		info.AudioStreamCount = len(audioTracks)
	} else {
		info.AudioStreamCount = 0
	}
	info.AudioLanguages = strings.Join(uniqueLanguages(audioTracks), ", ")
	info.Subtitles = strings.Join(uniqueLanguages(textTracks), ", ")

	return info, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !strings.EqualFold(v, "n/a") && !strings.EqualFold(v, "unknown") {
			return v
		}
	}
	return ""
}

func parseInt(value string) int {
	digits := extractNumber(value, false)
	if digits == "" {
		return 0
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return n
}

func parseInt64(value string) int64 {
	digits := extractNumber(value, false)
	if digits == "" {
		return 0
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func parseFloat(value string) float64 {
	digits := extractNumber(value, true)
	if digits == "" {
		return 0
	}
	f, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return 0
	}
	return f
}

func parseBitrate(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	lower := strings.ToLower(value)
	multiplier := float64(1)
	switch {
	case strings.Contains(lower, "kb"):
		multiplier = 1000
	case strings.Contains(lower, "mb"):
		multiplier = 1000 * 1000
	case strings.Contains(lower, "gb"):
		multiplier = 1000 * 1000 * 1000
	}
	num := parseFloat(value)
	if num == 0 {
		return parseInt64(value)
	}
	return int64(num * multiplier)
}

func extractNumber(value string, allowDecimal bool) string {
	var b strings.Builder
	started := false
	for _, r := range value {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
			started = true
			continue
		}
		if allowDecimal && (r == '.' || r == ',') {
			if r == ',' {
				b.WriteRune('.')
			} else {
				b.WriteRune(r)
			}
			allowDecimal = false
			started = true
			continue
		}
		if r == ' ' || r == '_' || r == '\u00a0' {
			if started {
				continue
			}
			continue
		}
		if started {
			break
		}
	}
	return b.String()
}

func uniqueLanguages(tracks []mediaInfoTrack) []string {
	if len(tracks) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	langs := make([]string, 0)
	for _, track := range tracks {
		lang := normalizeLanguage(track.LanguageString, track.Language)
		if lang == "" {
			continue
		}
		key := strings.ToLower(lang)
		if key == "und" || key == "undetermined" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		langs = append(langs, lang)
	}
	return langs
}

func normalizeLanguage(values ...string) string {
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		return trimmed
	}
	return ""
}
