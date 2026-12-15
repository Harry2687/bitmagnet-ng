package llm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const systemPrompt = `You classify BitTorrent releases from their name, total size, and largest files.
Respond ONLY with a single JSON object matching:
{"results":[{"index":0,"content_type":"movie|tv_show|music|ebook|comic|audiobook|game|software|xxx|unknown",` +
	`"title":"clean canonical title without quality/codec/group tags","year":2024,` +
	`"episodes":"S01E01","languages":["en"],"tags":[],"confidence":0.9}]}
Rules:
- Return one entry per input item using its exact integer "index".
- Use only the listed content_type values; use "unknown" with confidence <= 0.5 when uncertain.
- For movie or tv_show, provide a clean canonical title; omit year if unknown; use standard episodes (e.g. S01E01, S01).
- Use ISO 639-1 2-letter codes for languages.
- Use short lowercase kebab-case slugs for tags (e.g. "anime", "repack"), max 30 chars, or empty array.
- confidence must be a number between 0.0 and 1.0.`

type Classifier interface {
	Classify(ctx context.Context, input Input) (Output, error)
}

type Input struct {
	InfoHash           string     `json:"info_hash"`
	Name               string     `json:"name"`
	Size               uint       `json:"size"`
	FilesCount         uint       `json:"files_count,omitempty"`
	CurrentContentType string     `json:"current_content_type,omitempty"`
	CurrentBaseTitle   string     `json:"current_base_title,omitempty"`
	Files              []FileInfo `json:"files,omitempty"`
}

type FileInfo struct {
	Path      string `json:"path"`
	Size      uint   `json:"size"`
	Extension string `json:"extension,omitempty"`
}

type Output struct {
	ContentType string   `json:"content_type"`
	Title       string   `json:"title,omitempty"`
	Year        uint16   `json:"year,omitempty"`
	Episodes    string   `json:"episodes,omitempty"`
	Languages   []string `json:"languages,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Confidence  float64  `json:"confidence"`
}

func BuildInput(t model.Torrent, currentContentType, currentBaseTitle string) Input {
	input := Input{
		InfoHash:           t.InfoHash.String(),
		Name:               t.Name,
		Size:               t.Size,
		CurrentContentType: currentContentType,
		CurrentBaseTitle:   currentBaseTitle,
	}

	if t.FilesCount.Valid {
		input.FilesCount = t.FilesCount.Uint
	} else if len(t.Files) > 0 {
		input.FilesCount = uint(len(t.Files))
	}

	if len(t.Files) > 0 {
		sorted := slices.Clone(t.Files)
		slices.SortFunc(sorted, func(a, b model.TorrentFile) int {
			if c := cmp.Compare(b.Size, a.Size); c != 0 {
				return c
			}

			return cmp.Compare(a.Path, b.Path)
		})

		limit := min(len(sorted), defaultMaxPromptFiles)
		files := make([]FileInfo, 0, limit)
		pathBytes := 0

		for _, f := range sorted[:limit] {
			if pathBytes+len(f.Path) > defaultMaxPromptFileBytes && len(files) > 0 {
				break
			}

			fi := FileInfo{
				Path: f.Path,
				Size: f.Size,
			}
			if f.Extension.Valid {
				fi.Extension = f.Extension.String
			}

			files = append(files, fi)
			pathBytes += len(f.Path)
		}

		input.Files = files
	}

	return input
}

type chatCompletionRequest struct {
	Model          string          `json:"model"`
	Temperature    float64         `json:"temperature"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	Messages       []chatMessage   `json:"messages"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionChoice struct {
	Message chatMessage `json:"message"`
}

type chatCompletionResponse struct {
	Choices []chatCompletionChoice `json:"choices"`
}

type indexedInput struct {
	Index int `json:"index"`
	Input
}

type batchUserPrompt struct {
	Items []indexedInput `json:"items"`
}

type indexedOutput struct {
	Index int `json:"index"`
	Output
}

type batchModelResponse struct {
	Results []indexedOutput `json:"results"`
}

type httpBatchCaller struct {
	cfg        Config
	endpoint   string
	httpClient *http.Client
}

func newHTTPBatchCaller(cfg Config, httpClient *http.Client) (*httpBatchCaller, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil {
		return nil, fmt.Errorf("invalid LLM base_url: %w", err)
	}

	scheme := strings.ToLower(parsedURL.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("LLM base_url scheme must be http or https, got %q", parsedURL.Scheme)
	}

	if parsedURL.Host == "" || parsedURL.Hostname() == "" {
		return nil, errors.New("LLM base_url must specify a host")
	}

	if httpClient == nil {
		httpClient = &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
			},
		}
	}

	endpoint := strings.TrimRight(parsedURL.String(), "/") + "/chat/completions"

	return &httpBatchCaller{
		cfg:        cfg,
		endpoint:   endpoint,
		httpClient: httpClient,
	}, nil
}

func (c *httpBatchCaller) classifyBatch(ctx context.Context, inputs []Input) ([]Output, error) {
	if len(inputs) == 0 {
		return nil, nil
	}

	items := make([]indexedInput, len(inputs))
	for i, in := range inputs {
		items[i] = indexedInput{
			Index: i,
			Input: in,
		}
	}

	userContentBytes, err := json.Marshal(batchUserPrompt{Items: items})
	if err != nil {
		return nil, fmt.Errorf("marshal LLM prompt: %w", err)
	}

	payload := chatCompletionRequest{
		Model:          c.cfg.Model,
		Temperature:    0,
		ResponseFormat: &responseFormat{Type: "json_object"},
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: string(userContentBytes)},
		},
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal LLM request: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("build LLM request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	if apiKey := strings.TrimSpace(c.cfg.APIKey); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute LLM request: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, c.cfg.MaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read LLM response: %w", err)
	}

	if int64(len(respBody)) > c.cfg.MaxBodyBytes {
		return nil, fmt.Errorf("LLM response exceeded max body size of %d bytes", c.cfg.MaxBodyBytes)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("LLM endpoint returned HTTP %d", resp.StatusCode)
	}

	var completion chatCompletionResponse
	if err := json.Unmarshal(respBody, &completion); err != nil {
		return nil, fmt.Errorf("decode LLM completion envelope: %w", err)
	}

	if len(completion.Choices) == 0 {
		return nil, errors.New("LLM completion contained no choices")
	}

	return parseBatchContent(completion.Choices[0].Message.Content, len(inputs))
}

func parseBatchContent(raw string, expectedCount int) ([]Output, error) {
	cleaned := stripMarkdownCodeFence(stripThinkBlocks(raw))
	if cleaned == "" {
		return nil, errors.New("empty LLM message content")
	}

	var wrapped batchModelResponse
	if err := json.Unmarshal([]byte(cleaned), &wrapped); err != nil {
		return nil, fmt.Errorf("decode LLM JSON output: %w", err)
	}

	results := make([]Output, expectedCount)
	seen := make([]bool, expectedCount)

	if len(wrapped.Results) > 0 {
		for _, item := range wrapped.Results {
			if item.Index < 0 || item.Index >= expectedCount || seen[item.Index] {
				continue
			}

			out := item.Output
			out.Confidence = clampConfidence(out.Confidence)
			results[item.Index] = out
			seen[item.Index] = true
		}

		return results, nil
	}

	if expectedCount == 1 {
		var single Output
		if err := json.Unmarshal([]byte(cleaned), &single); err != nil {
			return nil, fmt.Errorf("decode single LLM JSON output: %w", err)
		}

		if single.ContentType != "" || single.Title != "" {
			single.Confidence = clampConfidence(single.Confidence)
			results[0] = single

			return results, nil
		}
	}

	return nil, errors.New("LLM response contained no results")
}

func stripThinkBlocks(raw string) string {
	result := raw

	for {
		lower := strings.ToLower(result)
		start := strings.Index(lower, "<think>")

		if start == -1 {
			return strings.TrimSpace(result)
		}

		endRel := strings.Index(lower[start:], "</think>")
		if endRel == -1 {
			return strings.TrimSpace(result[:start])
		}

		result = result[:start] + result[start+endRel+len("</think>"):]
	}
}

func stripMarkdownCodeFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}

	lines := strings.Split(trimmed, "\n")
	if len(lines) < 2 {
		return trimmed
	}

	end := len(lines)
	if strings.TrimSpace(lines[end-1]) == "```" {
		end--
	}

	return strings.TrimSpace(strings.Join(lines[1:end], "\n"))
}

func clampConfidence(c float64) float64 {
	if c < 0 {
		return 0
	}

	if c > 1 {
		return 1
	}

	return c
}
