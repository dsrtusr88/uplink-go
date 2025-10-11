package radarr

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	Base string
	Key  string
	h    *http.Client
}

func New(base, key string) *Client {
	return &Client{
		Base: stringsTrimRightSlash(base),
		Key:  key,
		h:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) Movies() ([]Movie, error) {
	u := fmt.Sprintf("%s/api/v3/movie?apikey=%s", c.Base, url.QueryEscape(c.Key))
	resp, err := c.h.Get(u)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	if resp.StatusCode != 200 { return nil, fmt.Errorf("radarr %s: %s", u, resp.Status) }
	var out []Movie
	return out, json.NewDecoder(resp.Body).Decode(&out)
}

type Movie struct {
	Id     int64  `json:"id"`
	Title  string `json:"title"`
	Year   int    `json:"year"`
	TmdbId int    `json:"tmdbId"`
	ImdbId string `json:"imdbId"`
	HasFile bool  `json:"hasFile"`
}

func stringsTrimRightSlash(s string) string {
	for len(s)>0 && s[len(s)-1]=='/' { s = s[:len(s)-1] }
	return s
}
