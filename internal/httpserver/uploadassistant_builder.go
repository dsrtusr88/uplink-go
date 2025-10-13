package httpserver

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/config"
)

type uploadAssistantBuilderEntry struct {
	Section    string
	Subsection string
	Key        string
	Type       config.UploadAssistantValueType
	Value      string
	Values     []string
}

func (e uploadAssistantBuilderEntry) toConfigEntry() config.UploadAssistantEntry {
	entry := config.UploadAssistantEntry{
		Section:    e.Section,
		Subsection: e.Subsection,
		Key:        e.Key,
		Type:       e.Type,
	}
	if e.Type == config.UploadAssistantValueList {
		entry.Values = append([]string(nil), e.Values...)
	} else if e.Type == config.UploadAssistantValueNone {
		entry.Value = ""
	} else {
		entry.Value = e.Value
	}
	return entry
}

func (e uploadAssistantBuilderEntry) DefaultDisplay() string {
	switch e.Type {
	case config.UploadAssistantValueBool:
		if strings.EqualFold(e.Value, "true") {
			return "True"
		}
		return "False"
	case config.UploadAssistantValueNone:
		return "None"
	case config.UploadAssistantValueList:
		quoted := make([]string, 0, len(e.Values))
		for _, v := range e.Values {
			quoted = append(quoted, strconv.Quote(v))
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	default:
		return e.Value
	}
}

func (e uploadAssistantBuilderEntry) ListTextValue() string {
	if len(e.Values) == 0 {
		return ""
	}
	return strings.Join(e.Values, "\n")
}

func (e uploadAssistantBuilderEntry) ValuesJSON() string {
	if len(e.Values) == 0 {
		return "[]"
	}
	var b bytes.Buffer
	b.WriteString("[")
	for i, v := range e.Values {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(strconv.Quote(v))
	}
	b.WriteString("]")
	return b.String()
}

type uploadAssistantBuilderSubsection struct {
	Name    string
	Entries []uploadAssistantBuilderEntry
}

type uploadAssistantBuilderSection struct {
	ID          string
	Label       string
	Description string
	Entries     []uploadAssistantBuilderEntry
	Subsections []uploadAssistantBuilderSubsection
}

var uploadAssistantBuilderSections = []uploadAssistantBuilderSection{
	{
		ID:          "default",
		Label:       "DEFAULT",
		Description: "Core settings from Upload Assistant's DEFAULT section.",
		Entries: []uploadAssistantBuilderEntry{
			{Section: "DEFAULT", Key: "update_notification", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "verbose_notification", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "tmdb_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "tvdb_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "tvdb_token", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "btn_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "img_host_1", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "img_host_2", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "img_host_3", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "img_host_4", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "img_host_5", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "imgbb_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "ptpimg_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "lensdump_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "ptscreens_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "onlyimage_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "dalexni_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "passtheima_ge_api", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "zipline_url", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "zipline_api_key", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "add_logo", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "logo_size", Type: config.UploadAssistantValueString, Value: "300"},
			{Section: "DEFAULT", Key: "logo_language", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "episode_overview", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "screens", Type: config.UploadAssistantValueString, Value: "4"},
			{Section: "DEFAULT", Key: "cutoff_screens", Type: config.UploadAssistantValueString, Value: "4"},
			{Section: "DEFAULT", Key: "thumbnail_size", Type: config.UploadAssistantValueString, Value: "350"},
			{Section: "DEFAULT", Key: "screens_per_row", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "frame_overlay", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "overlay_text_size", Type: config.UploadAssistantValueString, Value: "18"},
			{Section: "DEFAULT", Key: "tone_map", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "use_libplacebo", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "ffmpeg_is_good", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "ffmpeg_warmup", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "algorithm", Type: config.UploadAssistantValueString, Value: "mobius"},
			{Section: "DEFAULT", Key: "desat", Type: config.UploadAssistantValueString, Value: "10.0"},
			{Section: "DEFAULT", Key: "tonemapped_header", Type: config.UploadAssistantValueString, Value: "[center][code] Screenshots have been tonemapped for reference [/code][/center]"},
			{Section: "DEFAULT", Key: "process_limit", Type: config.UploadAssistantValueString, Value: "4"},
			{Section: "DEFAULT", Key: "threads", Type: config.UploadAssistantValueString, Value: "10"},
			{Section: "DEFAULT", Key: "ffmpeg_limit", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "multiScreens", Type: config.UploadAssistantValueString, Value: "2"},
			{Section: "DEFAULT", Key: "pack_thumb_size", Type: config.UploadAssistantValueString, Value: "300"},
			{Section: "DEFAULT", Key: "charLimit", Type: config.UploadAssistantValueString, Value: "14000"},
			{Section: "DEFAULT", Key: "fileLimit", Type: config.UploadAssistantValueString, Value: "2"},
			{Section: "DEFAULT", Key: "processLimit", Type: config.UploadAssistantValueString, Value: "10"},
			{Section: "DEFAULT", Key: "custom_description_header", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "screenshot_header", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "optimize_images", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "default_torrent_client", Type: config.UploadAssistantValueString, Value: "qbittorrent"},
			{Section: "DEFAULT", Key: "sfx_on_prompt", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "tracker_pass_checks", Type: config.UploadAssistantValueString, Value: "1"},
			{Section: "DEFAULT", Key: "use_largest_playlist", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "keep_images", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "only_id", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "use_sonarr", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "sonarr_url", Type: config.UploadAssistantValueString, Value: "http://localhost:8989"},
			{Section: "DEFAULT", Key: "sonarr_api_key", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "sonarr_url_1", Type: config.UploadAssistantValueString, Value: "http://my-second-instance:8989"},
			{Section: "DEFAULT", Key: "sonarr_api_key_1", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "use_radarr", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "radarr_url", Type: config.UploadAssistantValueString, Value: "http://localhost:7878"},
			{Section: "DEFAULT", Key: "radarr_api_key", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "radarr_url_1", Type: config.UploadAssistantValueString, Value: "http://my-second-instance:7878"},
			{Section: "DEFAULT", Key: "radarr_api_key_1", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DEFAULT", Key: "mkbrr", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "mkbrr_threads", Type: config.UploadAssistantValueString, Value: "0"},
			{Section: "DEFAULT", Key: "user_overrides", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "skip_auto_torrent", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "ping_unit3d", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "get_bluray_info", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "add_bluray_link", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "use_bluray_images", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "bluray_image_size", Type: config.UploadAssistantValueString, Value: "250"},
			{Section: "DEFAULT", Key: "bluray_score", Type: config.UploadAssistantValueFloat, Value: "94.5"},
			{Section: "DEFAULT", Key: "bluray_single_score", Type: config.UploadAssistantValueFloat, Value: "89.5"},
			{Section: "DEFAULT", Key: "keep_meta", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "print_tracker_messages", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "print_tracker_links", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DEFAULT", Key: "emby_dir", Type: config.UploadAssistantValueNone, Value: ""},
			{Section: "DEFAULT", Key: "emby_tv_dir", Type: config.UploadAssistantValueNone, Value: ""},
			{Section: "DEFAULT", Key: "search_requests", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "check_predb", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DEFAULT", Key: "prefer_max_16_torrent", Type: config.UploadAssistantValueBool, Value: "false"},
		},
		Subsections: []uploadAssistantBuilderSubsection{},
	},
	{
		ID:          "images",
		Label:       "IMAGES",
		Description: "Image badge URLs used when rendering tracker descriptions.",
		Entries: []uploadAssistantBuilderEntry{
			{Section: "IMAGES", Key: "imdb_75", Type: config.UploadAssistantValueString, Value: "https://i.imgur.com/Mux5ObG.png"},
			{Section: "IMAGES", Key: "tmdb_75", Type: config.UploadAssistantValueString, Value: "https://i.imgur.com/r3QzUbk.png"},
			{Section: "IMAGES", Key: "tvdb_75", Type: config.UploadAssistantValueString, Value: "https://i.imgur.com/UWtUme4.png"},
			{Section: "IMAGES", Key: "tvmaze_75", Type: config.UploadAssistantValueString, Value: "https://i.imgur.com/ZHEF5nE.png"},
			{Section: "IMAGES", Key: "mal_75", Type: config.UploadAssistantValueString, Value: "https://i.imgur.com/PBfdP3M.png"},
		},
		Subsections: []uploadAssistantBuilderSubsection{},
	},
	{
		ID:          "trackers",
		Label:       "TRACKERS",
		Description: "Tracker specific credentials, announcers, and behavior toggles.",
		Entries: []uploadAssistantBuilderEntry{
			{Section: "TRACKERS", Key: "default_trackers", Type: config.UploadAssistantValueString, Value: ""},
		},
		Subsections: []uploadAssistantBuilderSubsection{
			{
				Name: "ACM",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "ACM", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ACM", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ACM", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://eiga.moi/announce/customannounceurl"},
					{Section: "TRACKERS", Subsection: "ACM", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "AITHER",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "AITHER", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AITHER", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "AITHER", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AITHER", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "AITHER", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "AL",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "AL", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AL", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AL", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "ANT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "ANT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ANT", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ANT", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://anthelion.me/announce/customannounceurl"},
					{Section: "TRACKERS", Subsection: "ANT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "AR",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "AR", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AR", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AR", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AR", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "http://tracker.alpharatio.cc:2710/PASSKEY/announce"},
				},
			},
			{
				Name: "ASC",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "ASC", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ASC", Key: "uploader_status", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "ASC", Key: "custom_layout", Type: config.UploadAssistantValueString, Value: "2"},
					{Section: "TRACKERS", Subsection: "ASC", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://amigos-share.club/announce.php?passkey=PASSKEY"},
				},
			},
			{
				Name: "AZ",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "AZ", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "AZ", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.avistaz.to/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "AZ", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "AZ", Key: "check_for_rules", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "BHD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "BHD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BHD", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "BHD", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BHD", Key: "bhd_rss_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BHD", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://beyond-hd.me/announce/customannounceurl"},
					{Section: "TRACKERS", Subsection: "BHD", Key: "draft_default", Type: config.UploadAssistantValueString, Value: "False"},
					{Section: "TRACKERS", Subsection: "BHD", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "BHDTV",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "BHDTV", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BHDTV", Key: "api_key", Type: config.UploadAssistantValueString, Value: "found under https://www.bit-hdtv.com/my.php"},
					{Section: "TRACKERS", Subsection: "BHDTV", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://trackerr.bit-hdtv.com/announce"},
					{Section: "TRACKERS", Subsection: "BHDTV", Key: "my_announce_url", Type: config.UploadAssistantValueString, Value: "https://trackerr.bit-hdtv.com/passkey/announce"},
					{Section: "TRACKERS", Subsection: "BHDTV", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "BJS",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "BJS", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BJS", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.bj-share.info:2053/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "BJS", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "BJS", Key: "show_group_if_anon", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "BLU",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "BLU", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BLU", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "BLU", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BLU", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "BT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "BT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "BT", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://t.brasiltracker.org/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "BT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "CBR",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "CBR", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "CBR", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "CBR", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "CBR", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "CZ",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "CZ", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "CZ", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.cinemaz.to/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "CZ", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "CZ", Key: "check_for_rules", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "DC",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "DC", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "DC", Key: "passkey", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "DC", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "DC", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "DP",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "DP", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "DP", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "DP", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "DP", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "FF",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "FF", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FF", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FF", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FF", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.funfile.org:2711/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "FF", Key: "check_requests", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "FF", Key: "full_mediainfo", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "FL",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "FL", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FL", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FL", Key: "passkey", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FL", Key: "uploader_name", Type: config.UploadAssistantValueString, Value: "https://filelist.io/Custom_Announce_URL"},
					{Section: "TRACKERS", Subsection: "FL", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "FNP",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "FNP", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FNP", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FNP", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "FRIKI",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "FRIKI", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "FRIKI", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
			{
				Name: "GPW",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "GPW", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "GPW", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "GPW", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.greatposterwall.com/<PASSKEY>/announce"},
				},
			},
			{
				Name: "HDB",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "HDB", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HDB", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "HDB", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HDB", Key: "passkey", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HDB", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://hdbits.org/announce/Custom_Announce_URL"},
					{Section: "TRACKERS", Subsection: "HDB", Key: "img_rehost", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "HDS",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "HDS", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HDS", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "http://hd-space.pw/announce.php?pid=<PASSKEY>"},
					{Section: "TRACKERS", Subsection: "HDS", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "HDS", Key: "full_mediainfo", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "HDT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "HDT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HDT", Key: "url", Type: config.UploadAssistantValueString, Value: "https://hd-torrents.me/"},
					{Section: "TRACKERS", Subsection: "HDT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "HDT", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://hdts-announce.ru/announce.php?pid=<PASS_KEY/PID>"},
					{Section: "TRACKERS", Subsection: "HDT", Key: "full_mediainfo", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "HHD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "HHD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HHD", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HHD", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "HUNO",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "HUNO", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HUNO", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "HUNO", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "HUNO", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "ITT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "ITT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ITT", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ITT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "LCD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "LCD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LCD", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LCD", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "LDU",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "LDU", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LDU", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LDU", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "LST",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "LST", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LST", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "LST", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LST", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "LST", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "LST", Key: "draft", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "LT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "LT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LT", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "LT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "MTV",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "MTV", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "MTV", Key: "api_key", Type: config.UploadAssistantValueString, Value: "get from security page"},
					{Section: "TRACKERS", Subsection: "MTV", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "MTV", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "MTV", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "get from https://www.morethantv.me/upload.php"},
					{Section: "TRACKERS", Subsection: "MTV", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "MTV", Key: "otp_uri", Type: config.UploadAssistantValueString, Value: "OTP URI,"},
					{Section: "TRACKERS", Subsection: "MTV", Key: "skip_if_rehash", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "MTV", Key: "prefer_mtv_torrent", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "NBL",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "NBL", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "NBL", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "NBL", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.nebulance.io/insertyourpasskeyhere/announce"},
				},
			},
			{
				Name: "OE",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "OE", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "OE", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "OE", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "OE", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "OTW",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "OTW", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "OTW", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "OTW", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "OTW", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "PHD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PHD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PHD", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.privatehd.to/<PASSKEY>/announce"},
					{Section: "TRACKERS", Subsection: "PHD", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "PHD", Key: "check_for_rules", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "PT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PT", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "PTER",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PTER", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTER", Key: "passkey", Type: config.UploadAssistantValueString, Value: "passkey"},
					{Section: "TRACKERS", Subsection: "PTER", Key: "img_rehost", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "PTER", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTER", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTER", Key: "ptgen_api", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTER", Key: "anon", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "PTP",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PTP", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTP", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "PTP", Key: "add_web_source_to_desc", Type: config.UploadAssistantValueBool, Value: "true"},
					{Section: "TRACKERS", Subsection: "PTP", Key: "ApiUser", Type: config.UploadAssistantValueString, Value: "ptp api user"},
					{Section: "TRACKERS", Subsection: "PTP", Key: "ApiKey", Type: config.UploadAssistantValueString, Value: "ptp api key"},
					{Section: "TRACKERS", Subsection: "PTP", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTP", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTP", Key: "announce_url", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
			{
				Name: "PTS",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PTS", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTS", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://ptskit.kqbhek.com/announce.php?passkey=<PASSKEY>"},
				},
			},
			{
				Name: "PTT",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "PTT", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTT", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "PTT", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "R4E",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "R4E", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "R4E", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "R4E", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://racing4everyone.eu/announce/customannounceurl"},
					{Section: "TRACKERS", Subsection: "R4E", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "RAS",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "RAS", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RAS", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RAS", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "RF",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "RF", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RF", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RF", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "RTF",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "RTF", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RTF", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RTF", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RTF", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "RTF", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "get from upload page"},
					{Section: "TRACKERS", Subsection: "RTF", Key: "anon", Type: config.UploadAssistantValueBool, Value: "true"},
				},
			},
			{
				Name: "SAM",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "SAM", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SAM", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SAM", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "SHRI",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "SHRI", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SHRI", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SHRI", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "SHRI", Key: "use_italian_title", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "SN",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "SN", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SN", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SN", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tracker.swarmazon.club:8443/<YOUR_PASSKEY>/announce"},
				},
			},
			{
				Name: "SP",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "SP", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SP", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
			{
				Name: "SPD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "SPD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SPD", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SPD", Key: "passkey", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "SPD", Key: "channel", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
			{
				Name: "STC",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "STC", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "STC", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "STC", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "THR",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "THR", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "THR", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "THR", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "THR", Key: "img_api", Type: config.UploadAssistantValueString, Value: "get this from the forum post"},
					{Section: "TRACKERS", Subsection: "THR", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "http://www.torrenthr.org/announce.php?passkey=yourpasskeyhere"},
					{Section: "TRACKERS", Subsection: "THR", Key: "pronfo_api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "THR", Key: "pronfo_theme", Type: config.UploadAssistantValueString, Value: "pronfo theme code"},
					{Section: "TRACKERS", Subsection: "THR", Key: "pronfo_rapi_id", Type: config.UploadAssistantValueString, Value: "pronfo remote api id"},
					{Section: "TRACKERS", Subsection: "THR", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "TIK",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "TIK", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TIK", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TIK", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "TL",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "TL", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TL", Key: "api_upload", Type: config.UploadAssistantValueBool, Value: "true"},
					{Section: "TRACKERS", Subsection: "TL", Key: "passkey", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TL", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "TL", Key: "img_rehost", Type: config.UploadAssistantValueBool, Value: "true"},
					{Section: "TRACKERS", Subsection: "TL", Key: "full_mediainfo", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "TTG",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "TTG", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "username", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "password", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "login_question", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "login_answer", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "user_id", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TTG", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://totheglory.im/announce/"},
					{Section: "TRACKERS", Subsection: "TTG", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "TVC",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "TVC", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TVC", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "TVC", Key: "announce_url", Type: config.UploadAssistantValueString, Value: "https://tvchaosuk.com/announce/<PASSKEY>"},
					{Section: "TRACKERS", Subsection: "TVC", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "UHD",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "UHD", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "UHD", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "UHD", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "ULCX",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "ULCX", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ULCX", Key: "useAPI", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "ULCX", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "ULCX", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TRACKERS", Subsection: "ULCX", Key: "modq", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "UTP",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "UTP", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "UTP", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "UTP", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "YOINK",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "YOINK", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "YOINK", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "YOINK", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "YUS",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "YUS", Key: "link_dir_name", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "YUS", Key: "api_key", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TRACKERS", Subsection: "YUS", Key: "anon", Type: config.UploadAssistantValueBool, Value: "false"},
				},
			},
			{
				Name: "MANUAL",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TRACKERS", Subsection: "MANUAL", Key: "filebrowser", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
		},
	},
	{
		ID:          "torrent_clients",
		Label:       "TORRENT_CLIENTS",
		Description: "Connection profiles for supported torrent clients.",
		Entries:     []uploadAssistantBuilderEntry{},
		Subsections: []uploadAssistantBuilderSubsection{
			{
				Name: "qbittorrent",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "torrent_client", Type: config.UploadAssistantValueString, Value: "qbit"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qui_proxy_url", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "enable_search", Type: config.UploadAssistantValueBool, Value: "true"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_url", Type: config.UploadAssistantValueString, Value: "http://127.0.0.1"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_port", Type: config.UploadAssistantValueString, Value: "8080"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_user", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_pass", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "use_tracker_as_tag", Type: config.UploadAssistantValueBool, Value: "false"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_tag", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "qbit_cat", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "content_layout", Type: config.UploadAssistantValueString, Value: "Original"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "linking", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "allow_fallback", Type: config.UploadAssistantValueBool, Value: "true"},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "linked_folder", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "local_path", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "qbittorrent", Key: "remote_path", Type: config.UploadAssistantValueList, Values: []string{""}},
				},
			},
			{
				Name: "rtorrent",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "torrent_client", Type: config.UploadAssistantValueString, Value: "rtorrent"},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "rtorrent_url", Type: config.UploadAssistantValueString, Value: "https://user:password@server.host.tld:443/username/rutorrent/plugins/httprpc/action.php"},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "torrent_storage_dir", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "rtorrent_label", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "linking", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "linked_folder", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "local_path", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "rtorrent", Key: "remote_path", Type: config.UploadAssistantValueList, Values: []string{""}},
				},
			},
			{
				Name: "deluge",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "torrent_client", Type: config.UploadAssistantValueString, Value: "deluge"},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "deluge_url", Type: config.UploadAssistantValueString, Value: "localhost"},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "deluge_port", Type: config.UploadAssistantValueString, Value: "8080"},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "deluge_user", Type: config.UploadAssistantValueString, Value: "username"},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "deluge_pass", Type: config.UploadAssistantValueString, Value: "password"},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "torrent_storage_dir", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "local_path", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "deluge", Key: "remote_path", Type: config.UploadAssistantValueList, Values: []string{""}},
				},
			},
			{
				Name: "transmission",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "torrent_client", Type: config.UploadAssistantValueString, Value: "transmission"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_protocol", Type: config.UploadAssistantValueString, Value: "http"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_username", Type: config.UploadAssistantValueString, Value: "username"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_password", Type: config.UploadAssistantValueString, Value: "password"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_host", Type: config.UploadAssistantValueString, Value: "localhost"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_port", Type: config.UploadAssistantValueInt, Value: "9091"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_path", Type: config.UploadAssistantValueString, Value: "/transmission/rpc"},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "torrent_storage_dir", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "transmission_label", Type: config.UploadAssistantValueString, Value: ""},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "local_path", Type: config.UploadAssistantValueList, Values: []string{""}},
					{Section: "TORRENT_CLIENTS", Subsection: "transmission", Key: "remote_path", Type: config.UploadAssistantValueList, Values: []string{""}},
				},
			},
			{
				Name: "watch",
				Entries: []uploadAssistantBuilderEntry{
					{Section: "TORRENT_CLIENTS", Subsection: "watch", Key: "torrent_client", Type: config.UploadAssistantValueString, Value: "watch"},
					{Section: "TORRENT_CLIENTS", Subsection: "watch", Key: "watch_folder", Type: config.UploadAssistantValueString, Value: ""},
				},
			},
		},
	},
	{
		ID:          "discord",
		Label:       "DISCORD",
		Description: "Discord bot configuration copied from the example config.",
		Entries: []uploadAssistantBuilderEntry{
			{Section: "DISCORD", Key: "use_discord", Type: config.UploadAssistantValueBool, Value: "false"},
			{Section: "DISCORD", Key: "only_unattended", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DISCORD", Key: "send_upload_links", Type: config.UploadAssistantValueBool, Value: "true"},
			{Section: "DISCORD", Key: "discord_bot_token", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DISCORD", Key: "discord_channel_id", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DISCORD", Key: "discord_bot_description", Type: config.UploadAssistantValueString, Value: ""},
			{Section: "DISCORD", Key: "command_prefix", Type: config.UploadAssistantValueString, Value: "!"},
		},
		Subsections: []uploadAssistantBuilderSubsection{},
	},
}
