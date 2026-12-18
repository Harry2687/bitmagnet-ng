package external

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"time"
)

const (
	ProtocolBitmagnet = "bitmagnet"
	ProtocolArmiger   = "armiger"
	ProtocolWebhook   = "webhook"

	OnErrorIgnore    = "ignore"
	OnErrorUnmatched = "unmatched"
	OnErrorFail      = "fail"

	defaultProviderName          = "default"
	defaultTimeout               = 5 * time.Second
	maxTimeout                   = 60 * time.Second
	defaultMaxBodyBytes          = 2 * 1024 * 1024
	defaultBatchSize             = 32
	defaultMaxBatchWait          = 100 * time.Millisecond
	defaultMaxConcurrentRequests = 4
	defaultRateLimitBurst        = 4
)

// ProviderConfig defines a single external HTTP classifier provider in config.yml.
type ProviderConfig struct {
	Name                  string
	Disabled              bool
	Protocol              string
	URL                   string
	APIKey                string
	Headers               map[string]string
	Timeout               time.Duration
	MaxBodyBytes          int64
	AllowPrivate          *bool
	AllowedHosts          []string
	BatchSize             int
	MaxBatchWait          time.Duration
	MaxConcurrentRequests int
	RateLimit             time.Duration
	RateLimitBurst        int
	MinConfidence         *float64
	OnError               string
	OverwriteContentType  *bool
	OverwriteBaseTitle    *bool
	AllowPrePersist       *bool
	DeleteTags            []string
	ReplaceTagPrefixes    []string
}

// Config configures one top-level external classifier (env-friendly) and/or multiple named Providers.
type Config struct {
	Enabled               bool
	Name                  string
	Protocol              string
	URL                   string
	APIKey                string
	Headers               map[string]string
	Timeout               time.Duration
	MaxBodyBytes          int64
	AllowPrivate          bool
	AllowedHosts          []string
	BatchSize             int
	MaxBatchWait          time.Duration
	MaxConcurrentRequests int
	RateLimit             time.Duration
	RateLimitBurst        int
	MinConfidence         float64
	OnError               string
	OverwriteContentType  bool
	OverwriteBaseTitle    bool
	AllowPrePersist       bool
	DeleteTags            []string
	ReplaceTagPrefixes    []string
	Providers             []ProviderConfig
}

// ResolvedProvider is a validated, normalized provider ready for client construction.
type ResolvedProvider struct {
	Name                  string
	Protocol              string
	URL                   string
	ParsedURL             *url.URL
	APIKey                string
	Headers               map[string]string
	Timeout               time.Duration
	MaxBodyBytes          int64
	AllowPrivate          bool
	AllowedHosts          []string
	BatchSize             int
	MaxBatchWait          time.Duration
	MaxConcurrentRequests int
	RateLimit             time.Duration
	RateLimitBurst        int
	MinConfidence         float64
	OnError               string
	OverwriteContentType  bool
	OverwriteBaseTitle    bool
	AllowPrePersist       bool
	DeleteTags            []string
	ReplaceTagPrefixes    []string
}

// NewDefaultConfig returns default external classifier configuration (disabled by default).
func NewDefaultConfig() Config {
	return Config{
		Enabled:               false,
		Name:                  defaultProviderName,
		Protocol:              ProtocolBitmagnet,
		Timeout:               defaultTimeout,
		MaxBodyBytes:          defaultMaxBodyBytes,
		AllowPrivate:          true,
		BatchSize:             defaultBatchSize,
		MaxBatchWait:          defaultMaxBatchWait,
		MaxConcurrentRequests: defaultMaxConcurrentRequests,
		RateLimit:             0,
		RateLimitBurst:        defaultRateLimitBurst,
		MinConfidence:         0,
		OnError:               OnErrorIgnore,
		OverwriteContentType:  true,
		OverwriteBaseTitle:    false,
		AllowPrePersist:       false,
	}
}

// HasEnabledProviders reports whether at least one external classifier provider is enabled and configured.
func (c Config) HasEnabledProviders() bool {
	if c.Enabled && strings.TrimSpace(c.URL) != "" {
		return true
	}

	for _, p := range c.Providers {
		if !p.Disabled && strings.TrimSpace(p.URL) != "" {
			return true
		}
	}

	return false
}

// ResolvedProviders validates and normalizes all active external classifier providers in execution order.
func (c Config) ResolvedProviders() ([]ResolvedProvider, error) {
	base := normalizeBaseConfig(c)

	var out []ResolvedProvider

	seenNames := make(map[string]struct{})

	if base.Enabled {
		if strings.TrimSpace(base.URL) == "" {
			return nil, errors.New(
				"classifier.external.url is required when classifier.external.enabled is true",
			)
		}

		rp, err := resolveProvider(base, ProviderConfig{
			Name:     base.Name,
			Protocol: base.Protocol,
			URL:      base.URL,
		})
		if err != nil {
			return nil, fmt.Errorf("classifier.external: %w", err)
		}

		seenNames[rp.Name] = struct{}{}

		out = append(out, rp)
	}

	for i, p := range base.Providers {
		if p.Disabled {
			continue
		}

		rp, err := resolveProvider(base, p)
		if err != nil {
			return nil, fmt.Errorf("classifier.external.providers[%d]: %w", i, err)
		}

		if _, exists := seenNames[rp.Name]; exists {
			return nil, fmt.Errorf("duplicate external classifier provider name %q", rp.Name)
		}

		seenNames[rp.Name] = struct{}{}

		out = append(out, rp)
	}

	return out, nil
}

func normalizeBaseConfig(c Config) Config {
	if strings.TrimSpace(c.Name) == "" {
		c.Name = defaultProviderName
	}

	if strings.TrimSpace(c.Protocol) == "" {
		c.Protocol = ProtocolBitmagnet
	}

	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}

	if c.Timeout > maxTimeout {
		c.Timeout = maxTimeout
	}

	if c.MaxBodyBytes <= 0 {
		c.MaxBodyBytes = defaultMaxBodyBytes
	}

	if c.BatchSize <= 0 {
		c.BatchSize = defaultBatchSize
	}

	if c.MaxBatchWait <= 0 {
		c.MaxBatchWait = defaultMaxBatchWait
	}

	if c.MaxConcurrentRequests <= 0 {
		c.MaxConcurrentRequests = defaultMaxConcurrentRequests
	}

	if c.RateLimitBurst <= 0 {
		c.RateLimitBurst = defaultRateLimitBurst
	}

	if c.MinConfidence < 0 {
		c.MinConfidence = 0
	} else if c.MinConfidence > 1 {
		c.MinConfidence = 1
	}

	if strings.TrimSpace(c.OnError) == "" {
		c.OnError = OnErrorIgnore
	}

	return c
}

func resolveProvider(base Config, p ProviderConfig) (ResolvedProvider, error) {
	name := strings.ToLower(strings.TrimSpace(p.Name))
	if name == "" {
		return ResolvedProvider{}, errors.New("provider name must not be empty")
	}

	protocol := strings.ToLower(strings.TrimSpace(p.Protocol))
	if protocol == "" {
		protocol = strings.ToLower(strings.TrimSpace(base.Protocol))
	}

	switch protocol {
	case ProtocolBitmagnet, ProtocolArmiger, ProtocolWebhook:
	default:
		return ResolvedProvider{}, fmt.Errorf("unsupported protocol %q", protocol)
	}

	parsedURL, err := ParseHTTPURL(p.URL)
	if err != nil {
		return ResolvedProvider{}, err
	}

	if protocol == ProtocolArmiger && (parsedURL.Path == "" || parsedURL.Path == "/") {
		parsedURL.Path = "/v1/bitmagnet/classify"
	}

	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(base.APIKey)
	}

	var headers map[string]string
	if len(base.Headers) > 0 || len(p.Headers) > 0 {
		headers = make(map[string]string, len(base.Headers)+len(p.Headers))
		maps.Copy(headers, base.Headers)
		maps.Copy(headers, p.Headers)
	}

	timeout := p.Timeout
	if timeout <= 0 {
		timeout = base.Timeout
	}

	if timeout > maxTimeout {
		timeout = maxTimeout
	}

	maxBodyBytes := p.MaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = base.MaxBodyBytes
	}

	allowPrivate := base.AllowPrivate
	if p.AllowPrivate != nil {
		allowPrivate = *p.AllowPrivate
	}

	allowedHosts := base.AllowedHosts
	if len(p.AllowedHosts) > 0 {
		allowedHosts = p.AllowedHosts
	}

	batchSize := p.BatchSize
	if batchSize <= 0 {
		batchSize = base.BatchSize
	}

	maxBatchWait := p.MaxBatchWait
	if maxBatchWait <= 0 {
		maxBatchWait = base.MaxBatchWait
	}

	maxConcurrent := p.MaxConcurrentRequests
	if maxConcurrent <= 0 {
		maxConcurrent = base.MaxConcurrentRequests
	}

	rateLimit := p.RateLimit
	if rateLimit <= 0 {
		rateLimit = base.RateLimit
	}

	rateLimitBurst := p.RateLimitBurst
	if rateLimitBurst <= 0 {
		rateLimitBurst = base.RateLimitBurst
	}

	minConfidence := base.MinConfidence
	if p.MinConfidence != nil {
		minConfidence = *p.MinConfidence
	}

	if minConfidence < 0 {
		minConfidence = 0
	} else if minConfidence > 1 {
		minConfidence = 1
	}

	onError := strings.ToLower(strings.TrimSpace(p.OnError))
	if onError == "" {
		onError = strings.ToLower(strings.TrimSpace(base.OnError))
	}

	switch onError {
	case OnErrorIgnore, OnErrorUnmatched, OnErrorFail:
	default:
		return ResolvedProvider{}, fmt.Errorf("invalid on_error mode %q", onError)
	}

	overwriteCT := base.OverwriteContentType
	if p.OverwriteContentType != nil {
		overwriteCT = *p.OverwriteContentType
	}

	overwriteTitle := base.OverwriteBaseTitle
	if p.OverwriteBaseTitle != nil {
		overwriteTitle = *p.OverwriteBaseTitle
	}

	allowPrePersist := base.AllowPrePersist
	if p.AllowPrePersist != nil {
		allowPrePersist = *p.AllowPrePersist
	}

	rawDeleteTags := base.DeleteTags
	if len(p.DeleteTags) > 0 {
		rawDeleteTags = p.DeleteTags
	}

	deleteTags := normalizeLowerSlice(rawDeleteTags)

	rawReplacePrefixes := base.ReplaceTagPrefixes
	if len(p.ReplaceTagPrefixes) > 0 {
		rawReplacePrefixes = p.ReplaceTagPrefixes
	}

	replaceTagPrefixes := normalizeLowerSlice(rawReplacePrefixes)

	return ResolvedProvider{
		Name:                  name,
		Protocol:              protocol,
		URL:                   parsedURL.String(),
		ParsedURL:             parsedURL,
		APIKey:                apiKey,
		Headers:               headers,
		Timeout:               timeout,
		MaxBodyBytes:          maxBodyBytes,
		AllowPrivate:          allowPrivate,
		AllowedHosts:          append([]string(nil), allowedHosts...),
		BatchSize:             batchSize,
		MaxBatchWait:          maxBatchWait,
		MaxConcurrentRequests: maxConcurrent,
		RateLimit:             rateLimit,
		RateLimitBurst:        rateLimitBurst,
		MinConfidence:         minConfidence,
		OnError:               onError,
		OverwriteContentType:  overwriteCT,
		OverwriteBaseTitle:    overwriteTitle,
		AllowPrePersist:       allowPrePersist,
		DeleteTags:            deleteTags,
		ReplaceTagPrefixes:    replaceTagPrefixes,
	}, nil
}

func normalizeLowerSlice(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))

	for _, raw := range values {
		val := strings.ToLower(strings.TrimSpace(raw))
		if val == "" {
			continue
		}

		if _, ok := seen[val]; ok {
			continue
		}

		seen[val] = struct{}{}

		out = append(out, val)
	}

	if len(out) == 0 {
		return nil
	}

	return out
}
