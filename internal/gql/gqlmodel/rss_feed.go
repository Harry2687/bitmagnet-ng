package gqlmodel

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
)

type RssFeedQuery struct {
	RssFeed rss.Service
}

type RssFeedMutation struct {
	RssFeed rss.Service
}

type RssFeed struct {
	ID                  string
	Name                string
	URL                 string
	SourceKey           string
	Enabled             bool
	PollIntervalSeconds int
	FetchMetadata       bool
	DefaultContentType  *string
	DefaultTags         []string
	HeaderKeys          []string
	HasHeaders          bool
	LastPolledAt        *time.Time
	LastError           *string
	LastItemCount       int
	TotalImported       int
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type RssFeedListResult struct {
	Items []RssFeed
}

type RssFeedPollResult struct {
	Feed            RssFeed
	ItemsFound      int
	Imported        int
	Failed          int
	MetadataPending int
	Error           *string
}

type RssFeedTestResult struct {
	OK           bool
	ItemsFound   int
	SampleTitles []string
	Error        *string
}

func (q RssFeedQuery) List(ctx context.Context) (RssFeedListResult, error) {
	feeds, err := q.RssFeed.List(ctx)
	if err != nil {
		return RssFeedListResult{}, err
	}

	items := make([]RssFeed, 0, len(feeds))
	for _, f := range feeds {
		items = append(items, toGQLRssFeed(f))
	}

	return RssFeedListResult{Items: items}, nil
}

func (m RssFeedMutation) Create(
	ctx context.Context,
	input gen.RssFeedCreateInput,
) (RssFeed, error) {
	req := rss.CreateInput{
		Name: input.Name,
		URL:  input.URL,
	}

	if v, ok := input.SourceKey.ValueOK(); ok && v != nil {
		req.SourceKey = *v
	}

	if v, ok := input.Enabled.ValueOK(); ok && v != nil {
		req.Enabled = v
	}

	if v, ok := input.PollIntervalSeconds.ValueOK(); ok && v != nil {
		req.PollIntervalSeconds = v
	}

	if v, ok := input.FetchMetadata.ValueOK(); ok && v != nil {
		req.FetchMetadata = v
	}

	if v, ok := input.DefaultContentType.ValueOK(); ok && v != nil {
		req.DefaultContentType = v
	}

	if v, ok := input.DefaultTags.ValueOK(); ok {
		req.DefaultTags = v
	}

	if v, ok := input.Headers.ValueOK(); ok {
		req.Headers = headerInputsToMap(v)
	}

	created, err := m.RssFeed.Create(ctx, req)
	if err != nil {
		return RssFeed{}, err
	}

	return toGQLRssFeed(created), nil
}

func (m RssFeedMutation) Update(
	ctx context.Context,
	input gen.RssFeedUpdateInput,
) (RssFeed, error) {
	req := rss.UpdateInput{
		ID: input.ID,
	}

	if v, ok := input.Name.ValueOK(); ok && v != nil {
		req.Name = v
	}

	if v, ok := input.URL.ValueOK(); ok && v != nil {
		req.URL = v
	}

	if v, ok := input.SourceKey.ValueOK(); ok && v != nil {
		req.SourceKey = v
	}

	if v, ok := input.Enabled.ValueOK(); ok && v != nil {
		req.Enabled = v
	}

	if v, ok := input.PollIntervalSeconds.ValueOK(); ok && v != nil {
		req.PollIntervalSeconds = v
	}

	if v, ok := input.FetchMetadata.ValueOK(); ok && v != nil {
		req.FetchMetadata = v
	}

	if v, ok := input.DefaultContentType.ValueOK(); ok && v != nil {
		req.DefaultContentType = v
	}

	if v, ok := input.ClearContentType.ValueOK(); ok && v != nil && *v {
		req.ClearContentType = true
	}

	if v, ok := input.DefaultTags.ValueOK(); ok && v != nil {
		tags := v
		req.DefaultTags = &tags
	}

	if v, ok := input.ClearHeaders.ValueOK(); ok && v != nil && *v {
		req.ClearHeaders = true
	} else if v, ok := input.Headers.ValueOK(); ok && v != nil {
		req.Headers = headerInputsToMap(v)
		req.HasHeaders = true
	}

	updated, err := m.RssFeed.Update(ctx, req)
	if err != nil {
		return RssFeed{}, err
	}

	return toGQLRssFeed(updated), nil
}

func (m RssFeedMutation) Delete(ctx context.Context, id string) (*string, error) {
	return nil, m.RssFeed.Delete(ctx, id)
}

func (m RssFeedMutation) PollNow(ctx context.Context, id string) (RssFeedPollResult, error) {
	res, err := m.RssFeed.PollNow(ctx, id)
	if err != nil {
		return RssFeedPollResult{}, err
	}

	var errStr *string

	if res.Err != nil {
		s := res.Err.Error()
		errStr = &s
	}

	return RssFeedPollResult{
		Feed:            toGQLRssFeed(res.Feed),
		ItemsFound:      res.ItemsFound,
		Imported:        res.Imported,
		Failed:          res.Failed,
		MetadataPending: res.MetadataPending,
		Error:           errStr,
	}, nil
}

func (m RssFeedMutation) TestURL(
	ctx context.Context,
	input gen.RssFeedTestURLInput,
) (RssFeedTestResult, error) {
	var headers map[string]string
	if v, ok := input.Headers.ValueOK(); ok {
		headers = headerInputsToMap(v)
	}

	res := m.RssFeed.TestURL(ctx, input.URL, headers)

	var errStr *string

	if res.Error != "" {
		s := res.Error
		errStr = &s
	}

	return RssFeedTestResult{
		OK:           res.OK,
		ItemsFound:   res.ItemsFound,
		SampleTitles: res.SampleTitles,
		Error:        errStr,
	}, nil
}

func headerInputsToMap(inputs []gen.RssFeedHeaderInput) map[string]string {
	if len(inputs) == 0 {
		return map[string]string{}
	}

	out := make(map[string]string, len(inputs))
	for _, h := range inputs {
		out[h.Key] = h.Value
	}

	return out
}

func toGQLRssFeed(f rss.Feed) RssFeed {
	headerKeys := f.HeaderKeys()

	return RssFeed{
		ID:                  f.ID,
		Name:                f.Name,
		URL:                 f.URL,
		SourceKey:           f.SourceKey,
		Enabled:             f.Enabled,
		PollIntervalSeconds: f.PollIntervalSeconds,
		FetchMetadata:       f.FetchMetadata,
		DefaultContentType:  f.DefaultContentType,
		DefaultTags:         f.DefaultTags,
		HeaderKeys:          headerKeys,
		HasHeaders:          len(headerKeys) > 0,
		LastPolledAt:        f.LastPolledAt,
		LastError:           f.LastError,
		LastItemCount:       f.LastItemCount,
		TotalImported:       f.TotalImported,
		CreatedAt:           f.CreatedAt,
		UpdatedAt:           f.UpdatedAt,
	}
}
