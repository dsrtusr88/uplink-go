package qui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(rawURL, apiKey string) (*Client, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New("qui: empty url")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("qui: parse url: %w", err)
	}
	if parsed.Scheme == "" {
		parsed.Scheme = "http"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return &Client{
		baseURL:    strings.TrimRight(parsed.String(), "/"),
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 12 * time.Second},
	}, nil
}

func (c *Client) Health(ctx context.Context) error {
	if c == nil {
		return errors.New("qui: client is nil")
	}
	return c.do(ctx, http.MethodGet, "/health", nil, nil)
}

func (c *Client) Instances(ctx context.Context) ([]Instance, error) {
	if c == nil {
		return nil, errors.New("qui: client is nil")
	}
	var instances []Instance
	if err := c.do(ctx, http.MethodGet, "/api/instances", nil, &instances); err != nil {
		return nil, err
	}
	return instances, nil
}

func (c *Client) CreateClientAPIKey(ctx context.Context, name string, instanceID int) (*CreateClientAPIKeyResponse, error) {
	if c == nil {
		return nil, errors.New("qui: client is nil")
	}
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("qui: client name is required")
	}
	if instanceID <= 0 {
		return nil, errors.New("qui: instance id is required")
	}
	payload := CreateClientAPIKeyRequest{
		ClientName: name,
		InstanceID: instanceID,
	}
	var resp CreateClientAPIKeyResponse
	if err := c.do(ctx, http.MethodPost, "/api/client-api-keys", payload, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) do(ctx context.Context, method, relPath string, payload interface{}, v interface{}) error {
	if ctx == nil {
		ctx = context.Background()
	}
	fullURL := c.baseURL
	if relPath != "" {
		rel := strings.TrimSpace(relPath)
		if !strings.HasPrefix(rel, "/") {
			rel = "/" + rel
		}
		fullURL += rel
	}

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("qui: marshal payload: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, body)
	if err != nil {
		return fmt.Errorf("qui: new request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("X-API-Key", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("qui: http request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("qui: http %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	if v == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("qui: decode response: %w", err)
	}
	return nil
}

func JoinProxyURL(base string, proxyPath string) string {
	trimmedBase := strings.TrimRight(strings.TrimSpace(base), "/")
	if trimmedBase == "" {
		return strings.TrimSpace(proxyPath)
	}
	rel := strings.TrimSpace(proxyPath)
	if rel == "" {
		return trimmedBase
	}
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	return trimmedBase + rel
}

func ProxyURLWithInstance(base string, proxyPath string, instanceID int) string {
	combined := JoinProxyURL(base, proxyPath)
	if instanceID <= 0 {
		return combined
	}
	trimmed := strings.TrimRight(combined, "/")
	return trimmed + "/" + path.Clean(fmt.Sprintf("%d", instanceID))
}

type Instance struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Host          string  `json:"host"`
	Username      string  `json:"username"`
	BasicUsername *string `json:"basicUsername"`
	TLSSkipVerify bool    `json:"tlsSkipVerify"`
}

type ClientAPIKey struct {
	ID         int    `json:"id"`
	ClientName string `json:"clientName"`
	InstanceID int    `json:"instanceId"`
}

type CreateClientAPIKeyRequest struct {
	ClientName string `json:"clientName"`
	InstanceID int    `json:"instanceId"`
}

type CreateClientAPIKeyResponse struct {
	Key          string       `json:"key"`
	ProxyURL     string       `json:"proxyUrl"`
	ClientAPIKey ClientAPIKey `json:"clientApiKey"`
	Instance     Instance     `json:"instance"`
}
