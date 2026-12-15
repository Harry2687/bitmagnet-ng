package classifier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const (
	webhookName               = "webhook"
	webhookContentTypeUnknown = "unknown"
	webhookOnErrorUnmatch     = "unmatched"
	webhookOnErrorIgnore      = "ignore"
	webhookOnErrorFail        = "fail"
	maxWebhookRedirects       = 5
	maxWebhookRequestFiles    = 100
	minWebhookYear            = 1888
	maxWebhookYear            = 2100
)

type webhookAction struct{}

func (webhookAction) name() string {
	return webhookName
}

type webhookPayload struct {
	URL           string            `json:"url"`
	Method        string            `json:"method"`
	Headers       map[string]string `json:"headers"`
	Timeout       string            `json:"timeout"`
	OnError       string            `json:"on_error"`
	ApplyResponse *bool             `json:"apply_response"`
}

func mustWebhookPayloadJSONSchema() map[string]any {
	var schema map[string]any

	rawSchema := `{
		"type": "object",
		"properties": {
			"url": {"type": "string", "format": "uri", "minLength": 1},
			"method": {"type": "string", "enum": ["POST", "PUT", "PATCH"], "default": "POST"},
			"headers": {"type": "object", "additionalProperties": {"type": "string"}},
			"timeout": {"type": "string", "minLength": 1},
			"on_error": {"type": "string", "enum": ["unmatched", "ignore", "fail"], "default": "unmatched"},
			"apply_response": {"type": "boolean", "default": true}
		},
		"required": ["url"],
		"additionalProperties": false
	}`

	if err := json.Unmarshal([]byte(rawSchema), &schema); err != nil {
		panic(err)
	}

	return schema
}

var webhookPayloadSpec = payloadSingleKeyValue[webhookPayload]{
	key: webhookName,
	valueSpec: payloadMustSucceed[webhookPayload]{payloadStruct[webhookPayload]{
		jsonSchema: mustWebhookPayloadJSONSchema(),
	}},
	description: "Call an external HTTP webhook during classification",
}

func (webhookAction) JSONSchema() JSONSchema {
	return webhookPayloadSpec.JSONSchema()
}

type compiledWebhook struct {
	parsedURL     *url.URL
	method        string
	headers       map[string]string
	timeout       time.Duration
	onError       string
	applyResponse bool
}

func compileWebhook(p webhookPayload) (compiledWebhook, error) {
	parsedURL, err := parseWebhookHTTPURL(p.URL)
	if err != nil {
		return compiledWebhook{}, err
	}

	method := http.MethodPost
	if trimmed := strings.TrimSpace(p.Method); trimmed != "" {
		method = strings.ToUpper(trimmed)
	}

	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return compiledWebhook{}, fmt.Errorf("unsupported webhook HTTP method %q", p.Method)
	}

	var timeout time.Duration

	if trimmed := strings.TrimSpace(p.Timeout); trimmed != "" {
		parsedTimeout, timeoutErr := time.ParseDuration(trimmed)
		if timeoutErr != nil {
			return compiledWebhook{}, fmt.Errorf("invalid webhook timeout %q: %w", p.Timeout, timeoutErr)
		}

		if parsedTimeout <= 0 || parsedTimeout > maxWebhookTimeout {
			return compiledWebhook{}, fmt.Errorf(
				"webhook timeout %s must be between 0 and %s",
				parsedTimeout,
				maxWebhookTimeout,
			)
		}

		timeout = parsedTimeout
	}

	onError := webhookOnErrorUnmatch
	if trimmed := strings.TrimSpace(p.OnError); trimmed != "" {
		onError = strings.ToLower(trimmed)
	}

	switch onError {
	case webhookOnErrorUnmatch, webhookOnErrorIgnore, webhookOnErrorFail:
	default:
		return compiledWebhook{}, fmt.Errorf("invalid webhook on_error mode %q", p.OnError)
	}

	applyResponse := true
	if p.ApplyResponse != nil {
		applyResponse = *p.ApplyResponse
	}

	var headers map[string]string
	if len(p.Headers) > 0 {
		headers = maps.Clone(p.Headers)
	}

	return compiledWebhook{
		parsedURL:     parsedURL,
		method:        method,
		headers:       headers,
		timeout:       timeout,
		onError:       onError,
		applyResponse: applyResponse,
	}, nil
}

func (webhookAction) compileAction(ctx compilerContext) (action, error) {
	p, err := webhookPayloadSpec.Unmarshal(ctx)
	if err != nil {
		return action{}, ctx.error(err)
	}

	cfg, err := compileWebhook(p)
	if err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: func(ctx executionContext) (classification.Result, error) {
			return executeWebhook(ctx, cfg)
		},
	}, nil
}

func parseWebhookHTTPURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid webhook URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("webhook URL scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("webhook URL must specify a host")
	}

	return u, nil
}

func newWebhookHTTPClient(cfg WebhookConfig) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	if !cfg.AllowPrivate {
		dialer.Control = func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("invalid resolved address %q: %w", address, err)
			}

			addr, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("invalid resolved IP %q: %w", host, err)
			}

			if isPrivateOrReservedIP(addr) {
				return fmt.Errorf("webhook connection to non-public IP %s is disallowed", addr)
			}

			return nil
		}
	}

	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxWebhookRedirects {
				return errors.New("webhook exceeded maximum redirects")
			}

			return validateWebhookURL(req.URL, cfg)
		},
	}
}

func isPrivateOrReservedIP(addr netip.Addr) bool {
	addr = addr.Unmap()

	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		!addr.IsGlobalUnicast()
}

func validateWebhookURL(u *url.URL, cfg WebhookConfig) error {
	if u == nil {
		return errors.New("nil webhook URL")
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("disallowed webhook URL scheme %q", u.Scheme)
	}

	hostname := strings.ToLower(u.Hostname())
	host := strings.ToLower(u.Host)

	if hostname == "" {
		return errors.New("webhook URL missing host")
	}

	if !cfg.AllowPrivate {
		if addr, err := netip.ParseAddr(hostname); err == nil && isPrivateOrReservedIP(addr) {
			return fmt.Errorf("webhook host %q resolves to non-public IP", hostname)
		}
	}

	if len(cfg.AllowedHosts) > 0 {
		for _, allowed := range cfg.AllowedHosts {
			pattern := strings.ToLower(strings.TrimSpace(allowed))
			if pattern == "" {
				continue
			}

			if strings.HasPrefix(pattern, "*.") {
				suffix := pattern[1:]
				if strings.HasSuffix(hostname, suffix) && len(hostname) > len(suffix) {
					return nil
				}

				continue
			}

			if hostname == pattern || host == pattern {
				return nil
			}
		}

		return fmt.Errorf("webhook host %q is not in allowed_hosts", u.Host)
	}

	return nil
}

type webhookRequest struct {
	Torrent        webhookTorrentPayload        `json:"torrent"`
	Classification webhookClassificationPayload `json:"classification"`
}

type webhookTorrentPayload struct {
	InfoHash    string               `json:"info_hash"`
	Name        string               `json:"name"`
	BaseName    string               `json:"base_name"`
	Size        uint                 `json:"size"`
	FilesStatus string               `json:"files_status"`
	FilesCount  *uint                `json:"files_count,omitempty"`
	Extension   string               `json:"extension,omitempty"`
	Files       []webhookFilePayload `json:"files,omitempty"`
}

type webhookFilePayload struct {
	Path      string `json:"path"`
	Size      uint   `json:"size"`
	Extension string `json:"extension,omitempty"`
}

type webhookClassificationPayload struct {
	ContentType     string   `json:"content_type"`
	BaseTitle       string   `json:"base_title,omitempty"`
	Year            uint16   `json:"year,omitempty"`
	Languages       []string `json:"languages,omitempty"`
	Episodes        string   `json:"episodes,omitempty"`
	VideoResolution string   `json:"video_resolution,omitempty"`
	VideoSource     string   `json:"video_source,omitempty"`
	VideoCodec      string   `json:"video_codec,omitempty"`
	Video3D         string   `json:"video_3d,omitempty"`
	VideoModifier   string   `json:"video_modifier,omitempty"`
	ReleaseGroup    string   `json:"release_group,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	ContentSource   string   `json:"content_source,omitempty"`
	ContentID       string   `json:"content_id,omitempty"`
}

type webhookResponse struct {
	ContentType *string  `json:"content_type"`
	BaseTitle   *string  `json:"base_title"`
	Year        *uint16  `json:"year"`
	Languages   []string `json:"languages"`
	Tags        []string `json:"tags"`
	AddTags     []string `json:"add_tags"`
	RemoveTags  []string `json:"remove_tags"`
	Delete      bool     `json:"delete"`
	Unmatched   bool     `json:"unmatched"`
}

func buildWebhookRequest(t model.Torrent, cl classification.Result) webhookRequest {
	torrentPayload := webhookTorrentPayload{
		InfoHash:    t.InfoHash.String(),
		Name:        t.Name,
		BaseName:    t.BaseName(),
		Size:        t.Size,
		FilesStatus: string(t.FilesStatus),
	}

	if t.FilesCount.Valid {
		fc := t.FilesCount.Uint
		torrentPayload.FilesCount = &fc
	}

	if t.Extension.Valid {
		torrentPayload.Extension = t.Extension.String
	}

	if len(t.Files) > 0 {
		limit := min(len(t.Files), maxWebhookRequestFiles)
		files := make([]webhookFilePayload, 0, limit)

		for _, f := range t.Files[:limit] {
			fp := webhookFilePayload{
				Path: f.Path,
				Size: f.Size,
			}
			if f.Extension.Valid {
				fp.Extension = f.Extension.String
			}

			files = append(files, fp)
		}

		torrentPayload.Files = files
	}

	contentType := webhookContentTypeUnknown
	if cl.ContentType.Valid {
		contentType = string(cl.ContentType.ContentType)
	}

	clPayload := webhookClassificationPayload{
		ContentType:     contentType,
		BaseTitle:       cl.BaseTitle.String,
		Year:            uint16(cl.Date.Year),
		Episodes:        cl.Episodes.String(),
		VideoResolution: string(cl.VideoResolution.VideoResolution),
		VideoSource:     string(cl.VideoSource.VideoSource),
		VideoCodec:      string(cl.VideoCodec.VideoCodec),
		Video3D:         string(cl.Video3D.Video3D),
		VideoModifier:   string(cl.VideoModifier.VideoModifier),
		ReleaseGroup:    cl.ReleaseGroup.String,
	}

	if len(cl.Languages) > 0 {
		langs := make([]string, 0, len(cl.Languages))
		for lang := range cl.Languages {
			langs = append(langs, string(lang))
		}

		slices.Sort(langs)
		clPayload.Languages = langs
	}

	if len(cl.Tags) > 0 {
		tags := make([]string, 0, len(cl.Tags))
		for tag := range cl.Tags {
			tags = append(tags, tag)
		}

		slices.Sort(tags)
		clPayload.Tags = tags
	}

	if cl.Content != nil {
		clPayload.ContentSource = cl.Content.Source
		clPayload.ContentID = cl.Content.ID
	}

	return webhookRequest{
		Torrent:        torrentPayload,
		Classification: clPayload,
	}
}

func executeWebhook(ctx executionContext, cfg compiledWebhook) (classification.Result, error) {
	if apisEnabledVal, ok := ctx.flags["apis_enabled"]; ok {
		if enabled, isBool := apisEnabledVal.Value().(bool); isBool && !enabled {
			return ctx.result, nil
		}
	}

	if err := validateWebhookURL(cfg.parsedURL, ctx.webhookConfig); err != nil {
		return handleWebhookError(cfg.onError, ctx.result, err)
	}

	reqBodyBytes, err := json.Marshal(buildWebhookRequest(ctx.torrent, ctx.result))
	if err != nil {
		return handleWebhookError(cfg.onError, ctx.result, fmt.Errorf("marshal webhook payload: %w", err))
	}

	timeout := cfg.timeout
	if timeout <= 0 {
		timeout = ctx.webhookConfig.Timeout
	}

	if timeout <= 0 {
		timeout = defaultWebhookTimeout
	}

	if timeout > maxWebhookTimeout {
		timeout = maxWebhookTimeout
	}

	maxBodyBytes := ctx.webhookConfig.MaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = defaultWebhookMaxBodyBytes
	}

	reqCtx, cancel := context.WithTimeout(ctx.Context, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx,
		cfg.method,
		cfg.parsedURL.String(),
		bytes.NewReader(reqBodyBytes),
	)
	if err != nil {
		return handleWebhookError(cfg.onError, ctx.result, fmt.Errorf("build webhook request: %w", err))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	for k, v := range cfg.headers {
		req.Header.Set(k, v)
	}

	client := ctx.webhookClient
	if client == nil {
		client = newWebhookHTTPClient(ctx.webhookConfig)
	}

	resp, err := client.Do(req)
	if err != nil {
		return handleWebhookError(cfg.onError, ctx.result, fmt.Errorf("execute webhook request: %w", err))
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return handleWebhookError(cfg.onError, ctx.result, fmt.Errorf("read webhook response: %w", err))
	}

	if int64(len(body)) > maxBodyBytes {
		return handleWebhookError(
			cfg.onError,
			ctx.result,
			fmt.Errorf("webhook response exceeded max body size of %d bytes", maxBodyBytes),
		)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return handleWebhookError(
			cfg.onError,
			ctx.result,
			fmt.Errorf("webhook returned HTTP %d", resp.StatusCode),
		)
	}

	if !cfg.applyResponse || resp.StatusCode == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 {
		return ctx.result, nil
	}

	var parsedResp webhookResponse
	if err := json.Unmarshal(body, &parsedResp); err != nil {
		return handleWebhookError(cfg.onError, ctx.result, fmt.Errorf("decode webhook response: %w", err))
	}

	updated, err := applyWebhookResponse(ctx.result, parsedResp)
	if err != nil {
		if errors.Is(err, classification.ErrDeleteTorrent) || errors.Is(err, classification.ErrUnmatched) {
			return classification.Result{}, err
		}

		return handleWebhookError(cfg.onError, ctx.result, err)
	}

	return updated, nil
}

func applyWebhookResponse(cl classification.Result, resp webhookResponse) (classification.Result, error) {
	if resp.Delete {
		return classification.Result{}, classification.ErrDeleteTorrent
	}

	if resp.Unmatched {
		return classification.Result{}, classification.ErrUnmatched
	}

	if cl.Tags != nil {
		cl.Tags = maps.Clone(cl.Tags)
	}

	if cl.Languages != nil {
		cl.Languages = maps.Clone(cl.Languages)
	}

	if resp.ContentType != nil {
		trimmed := strings.TrimSpace(*resp.ContentType)
		if trimmed == "" || trimmed == webhookContentTypeUnknown {
			cl.ContentType = model.NullContentType{}
		} else {
			ct, err := model.ParseContentType(trimmed)
			if err != nil {
				return classification.Result{}, fmt.Errorf(
					"invalid webhook content_type %q: %w",
					trimmed,
					err,
				)
			}

			cl.ContentType = model.NewNullContentType(ct)
		}
	}

	if resp.BaseTitle != nil {
		trimmed := strings.TrimSpace(*resp.BaseTitle)
		if trimmed == "" {
			cl.BaseTitle = model.NullString{}
		} else {
			cl.BaseTitle = model.NewNullString(trimmed)
		}
	}

	if resp.Year != nil {
		switch {
		case *resp.Year == 0:
			cl.Date.Year = 0
		case *resp.Year < minWebhookYear || *resp.Year > maxWebhookYear:
			return classification.Result{}, fmt.Errorf("invalid webhook year %d", *resp.Year)
		default:
			cl.Date.Year = model.Year(*resp.Year)
		}
	}

	if len(resp.Languages) > 0 {
		if cl.Languages == nil {
			cl.Languages = make(model.Languages, len(resp.Languages))
		}

		for _, rawLang := range resp.Languages {
			parsedLang := model.ParseLanguage(strings.TrimSpace(rawLang))
			if !parsedLang.Valid {
				return classification.Result{}, fmt.Errorf("invalid webhook language %q", rawLang)
			}

			cl.Languages[parsedLang.Language] = struct{}{}
		}
	}

	for _, tag := range slices.Concat(resp.Tags, resp.AddTags) {
		if err := model.ValidateTagName(tag); err != nil {
			return classification.Result{}, fmt.Errorf("invalid webhook tag %q: %w", tag, err)
		}

		if cl.Tags == nil {
			cl.Tags = make(map[string]struct{})
		}

		cl.Tags[tag] = struct{}{}
	}

	for _, tag := range resp.RemoveTags {
		delete(cl.Tags, tag)
	}

	return cl, nil
}

func handleWebhookError(
	onError string,
	cl classification.Result,
	err error,
) (classification.Result, error) {
	switch onError {
	case webhookOnErrorIgnore:
		return cl, nil
	case webhookOnErrorFail:
		return classification.Result{}, err
	default:
		return classification.Result{}, classification.ErrUnmatched
	}
}
