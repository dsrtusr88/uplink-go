package mediainfo

import (
	"testing"
)

func TestParseMediaInfoJSON(t *testing.T) {
	raw := []byte(`{
  "media": {
    "track": [
      {"@type": "General", "Format": "Matroska", "Duration/String3": "1 h 58 min", "OverallBitRate": "9 500 kb/s"},
      {"@type": "Video", "Format": "HEVC", "Format_Commercial_IfAny": "HEVC", "BitRate": "8 000 kb/s", "Width": "3 840 pixels", "Height": "2 160 pixels", "FrameRate": "23.976 (24000/1001) FPS", "BitDepth": "10", "HDR_Format": "Dolby Vision", "HDR_Format_Compatibility": "HDR10"},
      {"@type": "Audio", "Format": "DTS", "Format_Commercial_IfAny": "DTS-HD MA", "BitRate": "1 500 kb/s", "Channel(s)": "6", "Language/String": "English"},
      {"@type": "Audio", "Format": "AAC", "BitRate": "192 kb/s", "Channel(s)": "2", "Language": "Spanish"},
      {"@type": "Text", "Format": "UTF-8", "Language/String": "English"},
      {"@type": "Text", "Format": "UTF-8", "Language": "Spanish"}
    ]
  }
}`)

	info, err := parseMediaInfoJSON(raw)
	if err != nil {
		t.Fatalf("parseMediaInfoJSON returned error: %v", err)
	}

	if info.Container != "Matroska" {
		t.Fatalf("unexpected container: %q", info.Container)
	}
	if info.VideoCodec != "HEVC" {
		t.Fatalf("unexpected video codec: %q", info.VideoCodec)
	}
	if info.VideoDynamicRange != "Dolby Vision" {
		t.Fatalf("unexpected HDR format: %q", info.VideoDynamicRange)
	}
	if info.VideoBitDepth != 10 {
		t.Fatalf("unexpected bit depth: %d", info.VideoBitDepth)
	}
	if info.VideoBitrate != 8000000 {
		t.Fatalf("unexpected video bitrate: %d", info.VideoBitrate)
	}
	if info.VideoFps != 23.976 {
		t.Fatalf("unexpected frame rate: %f", info.VideoFps)
	}
	if info.Width != 3840 || info.Height != 2160 {
		t.Fatalf("unexpected dimensions: %dx%d", info.Width, info.Height)
	}
	if info.Resolution != "2160p" {
		t.Fatalf("unexpected resolution: %q", info.Resolution)
	}
	if info.RunTime != "1 h 58 min" {
		t.Fatalf("unexpected runtime: %q", info.RunTime)
	}
	if info.AudioCodec != "DTS-HD MA" {
		t.Fatalf("unexpected audio codec: %q", info.AudioCodec)
	}
	if info.AudioBitrate != 1500000 {
		t.Fatalf("unexpected audio bitrate: %d", info.AudioBitrate)
	}
	if info.AudioChannels != 6 {
		t.Fatalf("unexpected audio channels: %f", info.AudioChannels)
	}
	if info.AudioStreamCount != 2 {
		t.Fatalf("unexpected audio stream count: %d", info.AudioStreamCount)
	}
	if info.AudioLanguages != "English, Spanish" {
		t.Fatalf("unexpected audio languages: %q", info.AudioLanguages)
	}
	if info.Subtitles != "English, Spanish" {
		t.Fatalf("unexpected subtitle languages: %q", info.Subtitles)
	}
}
