package bittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const transmissionSessionHeader = "X-Transmission-Session-Id"

type transmissionClient struct {
	cfg        TransmissionConfig
	rpcURL     *url.URL
	httpClient *http.Client
	mu         sync.Mutex
	sessionID  string
}

type transmissionRPCRequest struct {
	Method    string         `json:"method"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type transmissionRPCResponse struct {
	Result    string          `json:"result"`
	Arguments json.RawMessage `json:"arguments"`
}

func newTransmissionClient(
	cfg TransmissionConfig,
	timeout time.Duration,
	transport http.RoundTripper,
) *transmissionClient {
	rpcEndpoint := normalizeTransmissionURL(cfg.URL)
	parsedURL, _ := validateClientURL(rpcEndpoint)

	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxHTTPRedirects {
				return errors.New("transmission client exceeded maximum redirects")
			}

			_, err := validateClientURL(req.URL.String())

			return err
		},
	}

	return &transmissionClient{
		cfg:        cfg,
		rpcURL:     parsedURL,
		httpClient: client,
	}
}

func normalizeTransmissionURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}

	if strings.HasSuffix(strings.ToLower(trimmed), "/rpc") {
		return trimmed
	}

	return trimmed + "/transmission/rpc"
}

func (c *transmissionClient) Info() ClientInfo {
	configured := c.rpcURL != nil

	return ClientInfo{
		ID:              ClientIDTransmission,
		Name:            "Transmission",
		Enabled:         c.cfg.Enabled,
		Configured:      configured,
		URL:             c.cfg.URL,
		DefaultSavePath: c.cfg.DownloadDir,
		DefaultPaused:   c.cfg.Paused,
	}
}

func (c *transmissionClient) AddMagnet(ctx context.Context, req AddRequest) error {
	if !c.cfg.Enabled || c.rpcURL == nil {
		return ErrClientNotEnabled
	}

	args := map[string]any{
		"filename": req.MagnetURI,
	}

	downloadDir := strings.TrimSpace(req.SavePath)
	if downloadDir == "" {
		downloadDir = c.cfg.DownloadDir
	}

	if downloadDir != "" {
		args["download-dir"] = downloadDir
	}

	paused := c.cfg.Paused
	if req.Paused != nil {
		paused = *req.Paused
	}

	args["paused"] = paused

	resp, err := c.doRPC(ctx, "torrent-add", args)
	if err != nil {
		return err
	}

	if !strings.EqualFold(resp.Result, "success") {
		return fmt.Errorf("transmission torrent-add failed: %s", resp.Result)
	}

	return nil
}

func (c *transmissionClient) TestConnection(ctx context.Context) TestResult {
	if c.rpcURL == nil {
		return TestResult{OK: false, Error: "Transmission URL is not configured"}
	}

	resp, err := c.doRPC(ctx, "session-get", nil)
	if err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}

	if !strings.EqualFold(resp.Result, "success") {
		return TestResult{OK: false, Error: fmt.Sprintf("Transmission RPC error: %s", resp.Result)}
	}

	var args struct {
		Version string `json:"version"`
	}

	if len(resp.Arguments) > 0 {
		_ = json.Unmarshal(resp.Arguments, &args)
	}

	return TestResult{
		OK:      true,
		Version: strings.TrimSpace(args.Version),
	}
}

func (c *transmissionClient) doRPC(
	ctx context.Context,
	method string,
	args map[string]any,
) (transmissionRPCResponse, error) {
	payload, err := json.Marshal(transmissionRPCRequest{
		Method:    method,
		Arguments: args,
	})
	if err != nil {
		return transmissionRPCResponse{}, fmt.Errorf("marshal Transmission RPC request: %w", err)
	}

	for attempt := range 2 {
		c.mu.Lock()
		sessionID := c.sessionID
		c.mu.Unlock()

		req, reqErr := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			c.rpcURL.String(),
			bytes.NewReader(payload),
		)
		if reqErr != nil {
			return transmissionRPCResponse{}, fmt.Errorf("create Transmission RPC request: %w", reqErr)
		}

		req.Header.Set("Content-Type", "application/json")

		if sessionID != "" {
			req.Header.Set(transmissionSessionHeader, sessionID)
		}

		if c.cfg.Username != "" || c.cfg.Password != "" {
			req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
		}

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			return transmissionRPCResponse{}, fmt.Errorf("transmission RPC request failed: %w", doErr)
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusConflict && attempt == 0 {
			newSessionID := strings.TrimSpace(resp.Header.Get(transmissionSessionHeader))
			if newSessionID == "" {
				return transmissionRPCResponse{}, errors.New(
					"transmission returned 409 without session ID header",
				)
			}

			c.mu.Lock()
			c.sessionID = newSessionID
			c.mu.Unlock()

			continue
		}

		if readErr != nil {
			return transmissionRPCResponse{}, fmt.Errorf("read Transmission RPC response: %w", readErr)
		}

		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return transmissionRPCResponse{}, fmt.Errorf("transmission returned HTTP %d", resp.StatusCode)
		}

		var parsed transmissionRPCResponse
		if unmarshalErr := json.Unmarshal(body, &parsed); unmarshalErr != nil {
			return transmissionRPCResponse{}, fmt.Errorf(
				"decode Transmission RPC response: %w",
				unmarshalErr,
			)
		}

		return parsed, nil
	}

	return transmissionRPCResponse{}, errors.New("transmission RPC session negotiation failed")
}
