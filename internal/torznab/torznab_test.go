package torznab

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCategoryHas(t *testing.T) {
	t.Parallel()

	assert.True(t, CategoryMovies.Has(CategoryMovies.ID))
	assert.True(t, CategoryMovies.Has(CategoryMoviesHD.ID))
	assert.True(t, CategoryMovies.Has(CategoryMoviesUHD.ID))
	assert.False(t, CategoryMovies.Has(CategoryTV.ID))
	assert.False(t, CategoryMovies.Has(99999))
}

func TestProfileMergeDefaultsAndCapsXML(t *testing.T) {
	t.Parallel()

	merged := Profile{
		ID:           "custom",
		DefaultLimit: 250,
		MaxLimit:     100,
	}.MergeDefaults()
	assert.Equal(t, ProfileDefault.Title, merged.Title)
	assert.Equal(t, uint(100), merged.DefaultLimit)
	assert.Equal(t, uint(100), merged.MaxLimit)

	defaulted := Profile{ID: "empty"}.MergeDefaults()
	assert.Equal(t, ProfileDefault.DefaultLimit, defaulted.DefaultLimit)
	assert.Equal(t, ProfileDefault.MaxLimit, defaulted.MaxLimit)

	capsXML, err := merged.Caps().XML()
	require.NoError(t, err)
	assert.Contains(t, string(capsXML), xml.Header)
	assert.Contains(t, string(capsXML), `<caps>`)
	assert.Contains(t, string(capsXML), `title="bitmagnet"`)
	assert.Contains(t, string(capsXML), `max="100" default="100"`)
	assert.Contains(t, string(capsXML), `<tv-search available="yes"`)
}

func TestErrorAndSearchResultXML(t *testing.T) {
	t.Parallel()

	torznabErr := Error{Code: 201, Description: "incorrect parameter"}
	assert.Equal(t, "incorrect parameter", torznabErr.Error())

	errXML, err := torznabErr.XML()
	require.NoError(t, err)
	assert.Contains(t, string(errXML), `<error code="201" description="incorrect parameter"></error>`)

	pub := time.Date(2026, 12, 1, 14, 30, 0, 0, time.UTC)
	sr := SearchResult{
		Channel: SearchResultChannel{
			Title:   "bitmagnet-ng",
			PubDate: RSSDate(pub),
			Response: SearchResultResponse{
				Offset: 0,
				Total:  1,
			},
			Items: []SearchResultItem{
				{
					Title:   "Example.2026.1080p",
					Link:    "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
					Size:    2048,
					PubDate: RSSDate(pub),
					Enclosure: SearchResultItemEnclosure{
						URL:    "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
						Length: "2048",
						Type:   "application/x-bittorrent",
					},
					TorznabAttrs: []SearchResultItemTorznabAttr{
						{AttrName: AttrSeeders, AttrValue: "10"},
					},
				},
			},
		},
	}

	rawXML, err := sr.XML()
	require.NoError(t, err)

	xmlStr := string(rawXML)
	assert.Contains(t, xmlStr, `xmlns:atom="http://www.w3.org/2005/Atom"`)
	assert.Contains(t, xmlStr, `xmlns:torznab="http://torznab.com/schemas/2015/feed"`)
	assert.Contains(t, xmlStr, `<torznab:attr name="seeders" value="10"></torznab:attr>`)

	type parsedChannel struct {
		PubDate RSSDate `xml:"pubDate"`
	}

	var parsed struct {
		Channel parsedChannel `xml:"channel"`
	}

	require.NoError(t, xml.Unmarshal(rawXML, &parsed))
	assert.Equal(t, pub.Unix(), time.Time(parsed.Channel.PubDate).Unix())

	var badDate struct {
		PubDate RSSDate `xml:"pubDate"`
	}

	require.Error(t, xml.Unmarshal([]byte(`<root><pubDate>not-a-date</pubDate></root>`), &badDate))
}
