package theporndb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"
)

var ErrNotFound = errors.New("theporndb: scene not found")

type Client interface {
	SearchScenes(ctx context.Context, query string, date model.Date) ([]Scene, error)
}

type Site struct {
	ID   json.RawMessage `json:"id"`
	Name string          `json:"name"`
	Slug string          `json:"slug"`
}

type Performer struct {
	ID   json.RawMessage `json:"id"`
	Name string          `json:"name"`
	Slug string          `json:"slug"`
}

type Tag struct {
	ID   json.RawMessage `json:"id"`
	Name string          `json:"name"`
	Slug string          `json:"slug"`
}

type Scene struct {
	ID          string      `json:"id"`
	Slug        string      `json:"slug"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Date        string      `json:"date"`
	Duration    int         `json:"duration"`
	Poster      string      `json:"poster"`
	Image       string      `json:"image"`
	URL         string      `json:"url"`
	Site        *Site       `json:"site"`
	Performers  []Performer `json:"performers"`
	Tags        []Tag       `json:"tags"`
}

type scenesResponse struct {
	Data []Scene `json:"data"`
}

type cacheEntry struct {
	scenes []Scene
}

type client struct {
	cfg        Config
	baseURL    *url.URL
	initErr    error
	httpClient *http.Client
	limiter    *rate.Limiter
	sem        *semaphore.Weighted
	cache      *expirable.LRU[string, cacheEntry]
	sf         singleflight.Group
}

func NewClient(cfg Config, httpClient *http.Client) Client {
	norm := normalizeConfig(cfg)
	parsedURL, initErr := parseHTTPBaseURL(norm.BaseURL)

	if httpClient == nil {
		httpClient = &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
			},
		}
	}

	return &client{
		cfg:        norm,
		baseURL:    parsedURL,
		initErr:    initErr,
		httpClient: httpClient,
		limiter:    rate.NewLimiter(rate.Every(norm.RateLimit), norm.RateLimitBurst),
		sem:        semaphore.NewWeighted(int64(norm.MaxConcurrentRequests)),
		cache:      expirable.NewLRU[string, cacheEntry](defaultCacheSize, nil, defaultCacheTTL),
	}
}

func parseHTTPBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid theporndb base_url: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("theporndb base_url scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("theporndb base_url must specify a host")
	}

	return u, nil
}

func (c *client) SearchScenes(ctx context.Context, query string, date model.Date) ([]Scene, error) {
	if c.initErr != nil {
		return nil, c.initErr
	}

	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, ErrNotFound
	}

	dateStr := ""
	if date.Year != 0 && date.Month != 0 && date.Day != 0 {
		dateStr = fmt.Sprintf("%04d-%02d-%02d", date.Year, date.Month, date.Day)
	}

	cacheKey := strings.ToLower(trimmed) + "|" + dateStr
	if entry, ok := c.cache.Get(cacheKey); ok {
		if len(entry.scenes) == 0 {
			return nil, ErrNotFound
		}

		return entry.scenes, nil
	}

	val, err, _ := c.sf.Do(cacheKey, func() (any, error) {
		if entry, ok := c.cache.Get(cacheKey); ok {
			if len(entry.scenes) == 0 {
				return nil, ErrNotFound
			}

			return entry.scenes, nil
		}

		scenes, reqErr := c.doSearch(ctx, trimmed, dateStr)
		if reqErr != nil {
			if errors.Is(reqErr, ErrNotFound) {
				c.cache.Add(cacheKey, cacheEntry{})
			}

			return nil, reqErr
		}

		c.cache.Add(cacheKey, cacheEntry{scenes: scenes})

		return scenes, nil
	})
	if err != nil {
		return nil, err
	}

	scenes, ok := val.([]Scene)
	if !ok {
		return nil, errors.New("unexpected theporndb singleflight result type")
	}

	return scenes, nil
}

func (c *client) doSearch(ctx context.Context, query, dateStr string) ([]Scene, error) {
	if err := c.sem.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	defer c.sem.Release(1)

	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}

	endpoint := strings.TrimRight(c.baseURL.String(), "/") + "/scenes"

	reqURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("build theporndb endpoint: %w", err)
	}

	q := reqURL.Query()
	q.Set("q", query)

	if dateStr != "" {
		q.Set("date", dateStr)
	}

	reqURL.RawQuery = q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build theporndb request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	if apiKey := strings.TrimSpace(c.cfg.APIKey); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute theporndb request: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read theporndb response: %w", err)
	}

	if int64(len(body)) > defaultMaxBodyBytes {
		return nil, fmt.Errorf("theporndb response exceeded max body size of %d bytes", defaultMaxBodyBytes)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("theporndb returned HTTP %d", resp.StatusCode)
	}

	var parsed scenesResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode theporndb response: %w", err)
	}

	if len(parsed.Data) == 0 {
		return nil, ErrNotFound
	}

	return parsed.Data, nil
}
