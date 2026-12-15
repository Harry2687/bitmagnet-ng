package omdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"
)

var ErrNotFound = errors.New("omdb: content not found")

type Client interface {
	GetByIMDbID(ctx context.Context, imdbID string) (TitleResponse, error)
	SearchByTitle(
		ctx context.Context,
		title string,
		contentType model.ContentType,
		year model.Year,
	) (TitleResponse, error)
}

type TitleResponse struct {
	Title      string `json:"Title"`
	Year       string `json:"Year"`
	Released   string `json:"Released"`
	Runtime    string `json:"Runtime"`
	Genre      string `json:"Genre"`
	Plot       string `json:"Plot"`
	Language   string `json:"Language"`
	Poster     string `json:"Poster"`
	IMDbRating string `json:"imdbRating"`
	IMDbVotes  string `json:"imdbVotes"`
	IMDbID     string `json:"imdbID"`
	Type       string `json:"Type"`
	Response   string `json:"Response"`
	Error      string `json:"Error"`
}

type cacheEntry struct {
	resp     TitleResponse
	notFound bool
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
		return nil, fmt.Errorf("invalid omdb base_url: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("omdb base_url scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("omdb base_url must specify a host")
	}

	return u, nil
}

func (c *client) GetByIMDbID(ctx context.Context, imdbID string) (TitleResponse, error) {
	trimmed := strings.TrimSpace(imdbID)
	if trimmed == "" {
		return TitleResponse{}, ErrNotFound
	}

	params := url.Values{
		"i":    []string{trimmed},
		"plot": []string{"short"},
	}

	return c.lookup(ctx, "id:"+strings.ToLower(trimmed), params)
}

func (c *client) SearchByTitle(
	ctx context.Context,
	title string,
	contentType model.ContentType,
	year model.Year,
) (TitleResponse, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return TitleResponse{}, ErrNotFound
	}

	params := url.Values{
		"t":    []string{trimmed},
		"plot": []string{"short"},
	}

	omdbType := ""

	switch contentType {
	case model.ContentTypeMovie:
		omdbType = "movie"
	case model.ContentTypeTvShow:
		omdbType = "series"
	}

	if omdbType != "" {
		params.Set("type", omdbType)
	}

	if !year.IsNil() {
		params.Set("y", strconv.Itoa(int(year)))
	}

	key := fmt.Sprintf("t:%s|%s|%d", strings.ToLower(trimmed), omdbType, year)

	return c.lookup(ctx, key, params)
}

func (c *client) lookup(ctx context.Context, cacheKey string, params url.Values) (TitleResponse, error) {
	if c.initErr != nil {
		return TitleResponse{}, c.initErr
	}

	if entry, ok := c.cache.Get(cacheKey); ok {
		if entry.notFound {
			return TitleResponse{}, ErrNotFound
		}

		return entry.resp, nil
	}

	val, err, _ := c.sf.Do(cacheKey, func() (any, error) {
		if entry, ok := c.cache.Get(cacheKey); ok {
			if entry.notFound {
				return TitleResponse{}, ErrNotFound
			}

			return entry.resp, nil
		}

		resp, reqErr := c.doRequest(ctx, params)
		if reqErr != nil {
			if errors.Is(reqErr, ErrNotFound) {
				c.cache.Add(cacheKey, cacheEntry{notFound: true})
			}

			return TitleResponse{}, reqErr
		}

		c.cache.Add(cacheKey, cacheEntry{resp: resp})

		return resp, nil
	})
	if err != nil {
		return TitleResponse{}, err
	}

	resp, ok := val.(TitleResponse)
	if !ok {
		return TitleResponse{}, errors.New("unexpected omdb singleflight result type")
	}

	return resp, nil
}

func (c *client) doRequest(ctx context.Context, params url.Values) (TitleResponse, error) {
	if err := c.sem.Acquire(ctx, 1); err != nil {
		return TitleResponse{}, err
	}
	defer c.sem.Release(1)

	if err := c.limiter.Wait(ctx); err != nil {
		return TitleResponse{}, err
	}

	reqURL := *c.baseURL
	q := reqURL.Query()

	for k, vals := range params {
		for _, v := range vals {
			q.Set(k, v)
		}
	}

	q.Set("apikey", strings.TrimSpace(c.cfg.APIKey))
	reqURL.RawQuery = q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return TitleResponse{}, fmt.Errorf("build omdb request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TitleResponse{}, fmt.Errorf("execute omdb request: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxBodyBytes+1))
	if err != nil {
		return TitleResponse{}, fmt.Errorf("read omdb response: %w", err)
	}

	if int64(len(body)) > defaultMaxBodyBytes {
		return TitleResponse{}, fmt.Errorf(
			"omdb response exceeded max body size of %d bytes",
			defaultMaxBodyBytes,
		)
	}

	if resp.StatusCode == http.StatusNotFound {
		return TitleResponse{}, ErrNotFound
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return TitleResponse{}, fmt.Errorf("omdb returned HTTP %d", resp.StatusCode)
	}

	var parsed TitleResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return TitleResponse{}, fmt.Errorf("decode omdb response: %w", err)
	}

	if strings.EqualFold(parsed.Response, "False") {
		if strings.Contains(strings.ToLower(parsed.Error), "not found") ||
			strings.Contains(strings.ToLower(parsed.Error), "incorrect imdb id") {
			return TitleResponse{}, ErrNotFound
		}

		return TitleResponse{}, fmt.Errorf("omdb error: %s", parsed.Error)
	}

	if strings.TrimSpace(parsed.Title) == "" || strings.TrimSpace(parsed.IMDbID) == "" {
		return TitleResponse{}, ErrNotFound
	}

	return parsed, nil
}
