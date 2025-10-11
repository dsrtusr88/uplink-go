package radarr

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"time"
)

// Client is a tiny Radarr API client.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// NewClient builds a Client and normalizes the base URL to include /api/v3.
// This avoids using url.JoinPath (which returns two values and caused the build error).
func NewClient(rawBaseURL, apiKey string) (*Client, error) {
	if rawBaseURL == "" {
		return nil, fmt.Errorf("baseURL is required")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("apiKey is required")
	}

	u, err := url.Parse(rawBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse baseURL: %w", err)
	}

	// Ensure path always ends up like: <existing-path>/api/v3
	u.Path = path.Join(u.Path, "api", "v3")

	return &Client{
		BaseURL: u.String(),
		APIKey:  apiKey,
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
		},
	}, nil
}

// buildURL appends a resource path and adds the apikey query param.
func (c *Client) buildURL(p string, q map[string]string) (string, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", fmt.Errorf("parse client baseURL: %w", err)
	}

	u.Path = path.Join(u.Path, p)

	qq := u.Query()
	qq.Set("apikey", c.APIKey)
	for k, v := range q {
		qq.Set(k, v)
	}
	u.RawQuery = qq.Encode()

	return u.String(), nil
}
