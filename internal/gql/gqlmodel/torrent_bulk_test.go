package gqlmodel

import (
	"context"
	"errors"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubTorrentContentSearch struct {
	pages [][]search.TorrentContentResultItem
	calls int
	err   error
}

func (s *stubTorrentContentSearch) TorrentContent(
	_ context.Context,
	_ ...q.Option,
) (search.TorrentContentResult, error) {
	if s.err != nil {
		return search.TorrentContentResult{}, s.err
	}

	if s.calls >= len(s.pages) {
		return search.TorrentContentResult{}, nil
	}

	items := s.pages[s.calls]
	s.calls++

	return search.TorrentContentResult{Items: items}, nil
}

type stubBlockingManager struct {
	blocked    [][]protocol.ID
	flushFlags []bool
	flushCalls int
	err        error
}

func (*stubBlockingManager) Filter(_ context.Context, hashes []protocol.ID) ([]protocol.ID, error) {
	return hashes, nil
}

func (s *stubBlockingManager) Block(_ context.Context, hashes []protocol.ID, flush bool) error {
	if s.err != nil {
		return s.err
	}

	cp := append([]protocol.ID(nil), hashes...)
	s.blocked = append(s.blocked, cp)

	s.flushFlags = append(s.flushFlags, flush)

	return nil
}

func (s *stubBlockingManager) Flush(_ context.Context) error {
	s.flushCalls++
	return s.err
}

func makeResultItem(b byte) search.TorrentContentResultItem {
	var id protocol.ID

	id[0] = b

	return search.TorrentContentResultItem{
		TorrentContent: model.TorrentContent{
			InfoHash: id,
		},
	}
}

func TestForEachMatchingTorrentInfoHashBatch(t *testing.T) {
	t.Parallel()

	t.Run("paginates and deduplicates info hashes across batches", func(t *testing.T) {
		t.Parallel()

		stub := &stubTorrentContentSearch{
			pages: [][]search.TorrentContentResultItem{
				{makeResultItem(1), makeResultItem(1), makeResultItem(2)},
				{makeResultItem(3)},
			},
		}

		var batches [][]protocol.ID

		affected, err := ForEachMatchingTorrentInfoHashBatch(
			context.Background(),
			stub,
			TorrentContentSearchQueryInput{},
			3,
			func(_ context.Context, hashes []protocol.ID) error {
				batches = append(batches, hashes)
				return nil
			},
		)
		require.NoError(t, err)
		assert.Equal(t, 3, affected)
		assert.Equal(t, 2, stub.calls)
		require.Len(t, batches, 2)
		assert.Len(t, batches[0], 2)
		assert.Len(t, batches[1], 1)
	})

	t.Run("stops and returns error from callback", func(t *testing.T) {
		t.Parallel()

		stub := &stubTorrentContentSearch{
			pages: [][]search.TorrentContentResultItem{
				{makeResultItem(1), makeResultItem(2)},
				{makeResultItem(3)},
			},
		}
		boom := errors.New("boom")

		affected, err := ForEachMatchingTorrentInfoHashBatch(
			context.Background(),
			stub,
			TorrentContentSearchQueryInput{},
			2,
			func(_ context.Context, _ []protocol.ID) error {
				return boom
			},
		)
		require.ErrorIs(t, err, boom)
		assert.Equal(t, 0, affected)
		assert.Equal(t, 1, stub.calls)
	})
}

func TestDeleteTorrentsBySearch(t *testing.T) {
	t.Parallel()

	t.Run("blocks without flushing per batch and flushes once at the end", func(t *testing.T) {
		t.Parallel()

		stubSearch := &stubTorrentContentSearch{
			pages: [][]search.TorrentContentResultItem{
				{makeResultItem(1), makeResultItem(2)},
			},
		}
		blocker := &stubBlockingManager{}

		res, err := DeleteTorrentsBySearch(
			context.Background(),
			stubSearch,
			blocker,
			TorrentContentSearchQueryInput{},
		)
		require.NoError(t, err)
		assert.Equal(t, 2, res.AffectedCount)
		assert.Equal(t, []bool{false}, blocker.flushFlags)
		assert.Equal(t, 1, blocker.flushCalls)
	})

	t.Run("skips flush when no torrents match", func(t *testing.T) {
		t.Parallel()

		stubSearch := &stubTorrentContentSearch{}
		blocker := &stubBlockingManager{}

		res, err := DeleteTorrentsBySearch(
			context.Background(),
			stubSearch,
			blocker,
			TorrentContentSearchQueryInput{},
		)
		require.NoError(t, err)
		assert.Equal(t, 0, res.AffectedCount)
		assert.Equal(t, 0, blocker.flushCalls)
	})
}

func TestStripFacetAggregations(t *testing.T) {
	t.Parallel()

	aggTrue := true
	movie := model.ContentTypeMovie
	in := gen.TorrentContentFacetsInput{
		ContentType: graphql.OmittableOf(&gen.ContentTypeFacetInput{
			Aggregate: graphql.OmittableOf(&aggTrue),
			Filter:    graphql.OmittableOf([]*model.ContentType{&movie}),
		}),
		TorrentTag: graphql.OmittableOf(&gen.TorrentTagFacetInput{
			Aggregate: graphql.OmittableOf(&aggTrue),
			Filter:    graphql.OmittableOf([]string{"hd"}),
		}),
	}

	out := stripFacetAggregations(in)

	ct, ok := out.ContentType.ValueOK()
	require.True(t, ok)
	require.NotNil(t, ct)
	assert.False(t, ct.Aggregate.IsSet())
	assert.True(t, ct.Filter.IsSet())

	tag, ok := out.TorrentTag.ValueOK()
	require.True(t, ok)
	require.NotNil(t, tag)
	assert.False(t, tag.Aggregate.IsSet())
	assert.True(t, tag.Filter.IsSet())
}
