package radarr

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	base   string
	apiKey string
	http   *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		base:   baseURL,
		apiKey: apiKey,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) makeURL(path string, q url.Values) string {
	u, _ := url.Parse(c.base)
	u.Path = url.JoinPath(u.Path, path)
	if q == nil {
		q = url.Values{}
	}
	if c.apiKey != "" {
		q.Set("apikey", c.apiKey)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

type SystemStatus struct {
	Version string `json:"version"`
	AppName string `json:"appName"`
}

func (c *Client) Ping() (*SystemStatus, int, error) {
	req, _ := http.NewRequest("GET", c.makeURL("/api/v3/system/status", nil), nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var out SystemStatus
	if resp.StatusCode == 200 {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, resp.StatusCode, err
		}
	}
	return &out, resp.StatusCode, nil
}

type MovieFile struct {
	Quality struct {
		Quality struct {
			Name string `json:"name"`
		} `json:"quality"`
	} `json:"quality"`
	MediaInfo struct {
		VideoCodec string `json:"videoCodec"`
		AudioCodec string `json:"audioCodec"`
		Resolution string `json:"resolution"`
	} `json:"mediaInfo"`
	Size int64 `json:"size"`
}

type Movie struct {
	ID       int        `json:"id"`
	Title    string     `json:"title"`
	Year     int        `json:"year"`
	HasFile  bool       `json:"hasFile"`
	MovieFile *MovieFile `json:"movieFile,omitempty"`
	Path     string     `json:"path"`
	TmdbID   int        `json:"tmdbId"`
}

func (c *Client) Movies() ([]Movie, int, error) {
	req, _ := http.NewRequest("GET", c.makeURL("/api/v3/movie", nil), nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, resp.StatusCode, fmt.Errorf("radarr returned %d", resp.StatusCode)
	}

	var movies []Movie
	if err := json.NewDecoder(resp.Body).Decode(&movies); err != nil {
		return nil, resp.StatusCode, err
	}
	return movies, resp.StatusCode, nil
}
