package httpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
)

type roundTripperFunc func(req *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestHandleMoviesPagination(t *testing.T) {
	t.Setenv("UPLINK_CONFIG_PATH", filepath.Join(t.TempDir(), "config.json"))

	movies := make([]radarr.Movie, 12)
	for i := range movies {
		movies[i] = radarr.Movie{
			ID:      i + 1,
			Title:   fmt.Sprintf("Movie %02d", i+1),
			Year:    2000 + i,
			TmdbID:  1000 + i,
			ImdbID:  fmt.Sprintf("tt%07d", i+1),
			Genres:  []string{"Genre"},
			HasFile: true,
		}
	}

	payload, err := json.Marshal(movies)
	if err != nil {
		t.Fatalf("marshal movies: %v", err)
	}

	tpl, err := template.ParseGlob(filepath.Join("..", "..", "web", "templates", "*.tmpl"))
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	srv := &Server{
		templates: &templateStore{templates: tpl},
		analysis:  newAnalysisCoordinator(64, config.Config{}),
		cfg: &config.Config{
			RadarrURL: "https://radarr.local",
			RadarrKey: "key",
		},
	}

	srv.rad = &radarr.Client{
		BaseURL: "https://radarr.local/api/v3",
		APIKey:  "key",
		HTTP: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet {
				t.Fatalf("unexpected method: %s", req.Method)
			}
			if !strings.HasSuffix(req.URL.Path, "/movie") {
				t.Fatalf("unexpected path: %s", req.URL.Path)
			}
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Request:    req,
			}
			return resp, nil
		})},
	}

	firstReq := httptest.NewRequest(http.MethodGet, "/movies?tag=cats", nil)
	firstRec := httptest.NewRecorder()
	srv.handleMovies(firstRec, firstReq)
	firstRes := firstRec.Result()
	defer firstRes.Body.Close()
	if firstRes.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", firstRes.StatusCode)
	}
	firstBody, err := io.ReadAll(firstRes.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	bodyStr := string(firstBody)

	if !strings.Contains(bodyStr, "Movie 01") {
		t.Fatalf("page 1 missing first title: %s", bodyStr)
	}
	if strings.Contains(bodyStr, "Movie 11") {
		t.Fatalf("page 1 unexpectedly contains later title: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "Showing 1–10 of 12") {
		t.Fatalf("page 1 missing range summary: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "name=\"page\" value=\"2\"") {
		t.Fatalf("page 1 missing next page input: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "name=\"tag\" value=\"cats\"") {
		t.Fatalf("page 1 missing preserved filter: %s", bodyStr)
	}

	secondReq := httptest.NewRequest(http.MethodGet, "/movies?tag=cats&page=2&pageSize=10", nil)
	secondRec := httptest.NewRecorder()
	srv.handleMovies(secondRec, secondReq)
	secondRes := secondRec.Result()
	defer secondRes.Body.Close()
	if secondRes.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", secondRes.StatusCode)
	}
	secondBody, err := io.ReadAll(secondRes.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	secondStr := string(secondBody)

	if !strings.Contains(secondStr, "Movie 11") || !strings.Contains(secondStr, "Movie 12") {
		t.Fatalf("page 2 missing expected titles: %s", secondStr)
	}
	if strings.Contains(secondStr, "Movie 01") {
		t.Fatalf("page 2 unexpectedly contains earlier title: %s", secondStr)
	}
	if !strings.Contains(secondStr, "Showing 11–12 of 12") {
		t.Fatalf("page 2 missing range summary: %s", secondStr)
	}
	if strings.Contains(secondStr, ">Next</button>") {
		t.Fatalf("page 2 should not render next button: %s", secondStr)
	}
	if !strings.Contains(secondStr, ">Previous</button>") {
		t.Fatalf("page 2 missing previous button: %s", secondStr)
	}
	if !strings.Contains(secondStr, "name=\"page\" value=\"1\"") {
		t.Fatalf("page 2 missing previous page input: %s", secondStr)
	}
	if !strings.Contains(secondStr, "name=\"tag\" value=\"cats\"") {
		t.Fatalf("page 2 missing preserved filter: %s", secondStr)
	}
}

func TestSettingsTemplateRendersUploadAssistantJSON(t *testing.T) {
	tpl, err := template.ParseGlob(filepath.Join("..", "..", "web", "templates", "*.tmpl"))
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	entryViews := makeUploadAssistantEntryViews(nil)
	data := settingsPageData{
		Title:                   "Settings",
		UploadAssistantEntries:  entryViews,
		UploadAssistantTypes:    uploadAssistantTypeOptions(),
		UploadAssistantNextIdx:  len(entryViews),
		UploadAssistantUserArgs: "{\n  \"entries\": []\n}",
		UploadAssistantBuilder:  uploadAssistantBuilderSections,
		ActiveSection:           settingsSectionUserArgs,
	}

	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "settings.content", data); err != nil {
		t.Fatalf("execute template: %v", err)
	}

	html := buf.String()
	if !strings.Contains(html, "placeholder='{\"entries\": []}'") {
		t.Fatalf("settings template missing JSON placeholder: %s", html)
	}
	if !strings.Contains(html, "&#34;entries&#34;: []") {
		t.Fatalf("settings template did not HTML-escape user args content: %s", html)
	}
}
