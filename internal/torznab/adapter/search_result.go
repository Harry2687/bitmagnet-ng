package adapter

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
)

// TorrentContentResultToFeedResult renders a torrent content search result as an RSS 2.0 + Torznab feed.
func TorrentContentResultToFeedResult(
	title string,
	description string,
	link string,
	now time.Time,
	res search.TorrentContentResult,
) torznab.SearchResult {
	baseURL := feedBaseURLFromLink(link)
	entries := make([]torznab.SearchResultItem, 0, len(res.Items))

	for _, item := range res.Items {
		entries = append(entries, torrentContentResultItemToTorznabResultItem(item, baseURL, false))
	}

	return torznab.SearchResult{
		Channel: torznab.SearchResultChannel{
			Title:         title,
			Link:          link,
			Description:   description,
			Generator:     "bitmagnet",
			PubDate:       torznab.RSSDate(now),
			LastBuildDate: torznab.RSSDate(now),
			Response: torznab.SearchResultResponse{
				Offset: 0,
				Total:  uint(len(entries)),
			},
			Items: entries,
		},
	}
}

func torrentContentResultToTorznabResult(
	req torznab.SearchRequest,
	res search.TorrentContentResult,
) torznab.SearchResult {
	entries := make([]torznab.SearchResultItem, 0, len(res.Items))
	for _, item := range res.Items {
		entries = append(
			entries,
			torrentContentResultItemToTorznabResultItem(item, req.BaseURL, req.Profile.IncludeTags),
		)
	}

	return torznab.SearchResult{
		Channel: torznab.SearchResultChannel{
			Title: req.Profile.Title,
			Response: torznab.SearchResultResponse{
				Offset: req.Offset.Uint,
				// Total:  res.TotalCount,
			},
			Items: entries,
		},
	}
}

func torrentContentResultItemToTorznabResultItem(
	item search.TorrentContentResultItem,
	baseURL string,
	includeTags bool,
) torznab.SearchResultItem {
	category := "Unknown"
	if item.ContentType.Valid {
		category = item.ContentType.ContentType.Label()
	}

	categoryIDs := itemCategoryIDs(item)
	magnetURI := item.Torrent.MagnetURI()

	attrs := make([]torznab.SearchResultItemTorznabAttr, 0, 8+len(categoryIDs))
	attrs = append(attrs,
		torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrInfoHash,
			AttrValue: item.Torrent.InfoHash.String(),
		},
		torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrMagnetURL,
			AttrValue: magnetURI,
		},
	)

	for _, catID := range categoryIDs {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrCategory,
			AttrValue: strconv.Itoa(catID),
		})
	}

	attrs = append(attrs,
		torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrSize,
			AttrValue: strconv.FormatUint(uint64(item.Torrent.Size), 10),
		},
		torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrPublishDate,
			AttrValue: item.PublishedAt.Format(torznab.RssDateDefaultFormat),
		},
	)
	seeders := item.Torrent.Seeders()
	leechers := item.Torrent.Leechers()

	if seeders.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrSeeders,
			AttrValue: strconv.Itoa(int(seeders.Uint)),
		})
	}

	if leechers.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrLeechers,
			AttrValue: strconv.Itoa(int(leechers.Uint)),
		})
	}

	if leechers.Valid && seeders.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrPeers,
			AttrValue: strconv.Itoa(int(leechers.Uint) + int(seeders.Uint)),
		})
	}

	if len(item.Torrent.Files) > 0 {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrFiles,
			AttrValue: strconv.Itoa(len(item.Torrent.Files)),
		})
	}

	if !item.Content.ReleaseYear.IsNil() {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrYear,
			AttrValue: strconv.Itoa(int(item.Content.ReleaseYear)),
		})
	}

	if len(item.Episodes) > 0 {
		// should we be adding all seasons and episodes here?
		seasons := item.Episodes.SeasonEntries()
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrSeason,
			AttrValue: strconv.Itoa(seasons[0].Season),
		})

		if len(seasons[0].Episodes) > 0 {
			attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
				AttrName:  torznab.AttrEpisode,
				AttrValue: strconv.Itoa(seasons[0].Episodes[0]),
			})
		}
	}

	if item.VideoCodec.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrVideo,
			AttrValue: item.VideoCodec.VideoCodec.Label(),
		})
	}

	if item.VideoResolution.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrResolution,
			AttrValue: item.VideoResolution.VideoResolution.Label(),
		})
	}

	if item.ReleaseGroup.Valid {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrTeam,
			AttrValue: item.ReleaseGroup.String,
		})
	}

	if tmdbID, ok := item.Content.Identifier("tmdb"); ok {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrTmdb,
			AttrValue: tmdbID,
		})
	}

	if imdbID, ok := item.Content.Identifier("imdb"); ok {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrImdb,
			AttrValue: strings.TrimPrefix(imdbID, "tt"),
		})
	}

	if tvdbID, ok := item.Content.Identifier(model.SourceTvdb); ok {
		attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrTvdb,
			AttrValue: tvdbID,
		})
	}

	if includeTags && len(item.Torrent.Tags) > 0 {
		tagNames := make([]string, 0, len(item.Torrent.Tags))
		seen := make(map[string]struct{}, len(item.Torrent.Tags))

		for _, tag := range item.Torrent.Tags {
			name := strings.TrimSpace(tag.Name)
			if name == "" {
				continue
			}

			if _, ok := seen[name]; ok {
				continue
			}

			seen[name] = struct{}{}

			tagNames = append(tagNames, name)
		}

		slices.Sort(tagNames)

		for _, name := range tagNames {
			attrs = append(attrs, torznab.SearchResultItemTorznabAttr{
				AttrName:  torznab.AttrTag,
				AttrValue: name,
			})
		}
	}

	guid := &torznab.SearchResultItemGUID{
		IsPermaLink: false,
		Value:       item.InfoHash.String(),
	}

	var comments string

	if trimmedBase := strings.TrimRight(baseURL, "/"); trimmedBase != "" {
		permalink := trimmedBase + "/webui/torrents/permalink/" + item.InfoHash.String()
		guid = &torznab.SearchResultItemGUID{
			IsPermaLink: true,
			Value:       permalink,
		}
		comments = permalink
	}

	return torznab.SearchResultItem{
		Title:    item.Torrent.Name,
		Size:     item.Torrent.Size,
		Category: category,
		GUID:     guid,
		Link:     magnetURI,
		Comments: comments,
		PubDate:  torznab.RSSDate(item.PublishedAt),
		Enclosure: torznab.SearchResultItemEnclosure{
			URL:    magnetURI,
			Type:   "application/x-bittorrent;x-scheme-handler/magnet",
			Length: strconv.FormatUint(uint64(item.Torrent.Size), 10),
		},
		TorznabAttrs: attrs,
	}
}

func itemCategoryIDs(item search.TorrentContentResultItem) []int {
	if !item.ContentType.Valid {
		return []int{torznab.CategoryOther.ID}
	}

	switch item.ContentType.ContentType {
	case model.ContentTypeMovie:
		ids := []int{torznab.CategoryMovies.ID}

		if item.VideoResolution.Valid {
			switch item.VideoResolution.VideoResolution {
			case model.VideoResolutionV480p:
				ids = append(ids, torznab.CategoryMoviesSD.ID)
			case model.VideoResolutionV720p, model.VideoResolutionV1080p, model.VideoResolutionV1440p:
				ids = append(ids, torznab.CategoryMoviesHD.ID)
			case model.VideoResolutionV2160p:
				ids = append(ids, torznab.CategoryMoviesHD.ID, torznab.CategoryMoviesUHD.ID)
			case model.VideoResolutionV360p, model.VideoResolutionV576p:
				ids = append(ids, torznab.CategoryMoviesSD.ID)
			}
		}

		if item.Video3D.Valid {
			ids = append(ids, torznab.CategoryMovies3D.ID)
		}

		return ids
	case model.ContentTypeTvShow:
		ids := []int{torznab.CategoryTV.ID}

		if item.VideoResolution.Valid {
			switch item.VideoResolution.VideoResolution {
			case model.VideoResolutionV360p, model.VideoResolutionV480p, model.VideoResolutionV576p:
				ids = append(ids, torznab.CategoryTVSD.ID)
			case model.VideoResolutionV720p, model.VideoResolutionV1080p, model.VideoResolutionV1440p:
				ids = append(ids, torznab.CategoryTVHD.ID)
			case model.VideoResolutionV2160p:
				ids = append(ids, torznab.CategoryTVHD.ID, torznab.CategoryTVUHD.ID)
			}
		}

		return ids
	case model.ContentTypeMusic:
		return []int{torznab.CategoryAudio.ID}
	case model.ContentTypeEbook:
		return []int{torznab.CategoryBooks.ID}
	case model.ContentTypeComic:
		return []int{torznab.CategoryBooksComics.ID}
	case model.ContentTypeAudiobook:
		return []int{torznab.CategoryAudioAudiobook.ID}
	case model.ContentTypeSoftware:
		return []int{torznab.CategoryPC.ID}
	case model.ContentTypeGame:
		return []int{torznab.CategoryPCGames.ID}
	case model.ContentTypeXxx:
		return []int{torznab.CategoryXXX.ID}
	default:
		return []int{torznab.CategoryOther.ID}
	}
}

func feedBaseURLFromLink(feedLink string) string {
	u, err := url.Parse(strings.TrimSpace(feedLink))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}

	basePath := ""
	if idx := strings.Index(u.Path, "/feeds/"); idx > 0 {
		basePath = strings.TrimRight(u.Path[:idx], "/")
	}

	return u.Scheme + "://" + u.Host + basePath
}
