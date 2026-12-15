package rss

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	bitmagnetmetainfo "github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

// ParsedEntry represents a single torrent release parsed from an RSS 2.0, Atom, or Torznab feed.
type ParsedEntry struct {
	GUID          string
	Title         string
	InfoHash      protocol.ID
	MagnetURI     string
	TorrentURL    string
	Size          uint
	Seeders       model.NullUint
	Leechers      model.NullUint
	PublishedAt   time.Time
	ContentType   model.NullContentType
	ContentSource model.NullString
	ContentID     model.NullString
	Tags          []string
}

// TorrentMeta holds metadata decoded from a .torrent metainfo payload.
type TorrentMeta struct {
	InfoHash protocol.ID
	Name     string
	Size     uint
	Private  bool
	Files    []importer.ItemFile
}

type rssDocument struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title string    `xml:"title"`
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title      string         `xml:"title"`
	GUID       string         `xml:"guid"`
	Link       string         `xml:"link"`
	PubDate    string         `xml:"pubDate"`
	Size       string         `xml:"size"`
	Enclosures []rssEnclosure `xml:"enclosure"`
	Categories []string       `xml:"category"`
	Attrs      []torznabAttr  `xml:"attr"`
}

type rssEnclosure struct {
	URL    string `xml:"url,attr"`
	Length string `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type torznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID         string         `xml:"id"`
	Title      string         `xml:"title"`
	Published  string         `xml:"published"`
	Updated    string         `xml:"updated"`
	Links      []atomLink     `xml:"link"`
	Categories []atomCategory `xml:"category"`
	Attrs      []torznabAttr  `xml:"attr"`
}

type atomLink struct {
	Href   string `xml:"href,attr"`
	Rel    string `xml:"rel,attr"`
	Type   string `xml:"type,attr"`
	Length string `xml:"length,attr"`
}

type atomCategory struct {
	Term  string `xml:"term,attr"`
	Label string `xml:"label,attr"`
}

// ParseFeed parses an RSS 2.0, Atom, or Torznab XML document into ParsedEntry records.
func ParseFeed(data []byte) ([]ParsedEntry, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty feed document")
	}

	rootName, err := detectXMLRoot(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid XML feed: %w", err)
	}

	switch strings.ToLower(rootName) {
	case "rss":
		var doc rssDocument
		if err := xml.Unmarshal(trimmed, &doc); err != nil {
			return nil, fmt.Errorf("decode RSS feed: %w", err)
		}

		return parseRSSItems(doc.Channel.Items), nil
	case "feed":
		var doc atomFeed
		if err := xml.Unmarshal(trimmed, &doc); err != nil {
			return nil, fmt.Errorf("decode Atom feed: %w", err)
		}

		return parseAtomEntries(doc.Entries), nil
	default:
		return nil, fmt.Errorf("unsupported feed root element <%s>", rootName)
	}
}

func detectXMLRoot(data []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))

	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", errors.New("missing XML root element")
			}

			return "", err
		}

		if start, ok := tok.(xml.StartElement); ok {
			return start.Name.Local, nil
		}
	}
}

func parseRSSItems(items []rssItem) []ParsedEntry {
	entries := make([]ParsedEntry, 0, len(items))

	for _, item := range items {
		entry := ParsedEntry{
			GUID:        strings.TrimSpace(item.GUID),
			Title:       strings.TrimSpace(item.Title),
			PublishedAt: parseFeedTime(item.PubDate),
		}

		if entry.Size == 0 {
			entry.Size = parseUintString(item.Size)
		}

		applyCandidateURL(&entry, item.Link, "")

		for _, enc := range item.Enclosures {
			if entry.Size == 0 {
				entry.Size = parseUintString(enc.Length)
			}

			applyCandidateURL(&entry, enc.URL, enc.Type)
		}

		applyCandidateURL(&entry, item.GUID, "")
		applyTorznabAttrs(&entry, item.Attrs)

		for _, cat := range item.Categories {
			if !entry.ContentType.Valid {
				if ct := mapCategoryToContentType(cat); ct.Valid {
					entry.ContentType = ct
				}
			}
		}

		finalizeParsedEntry(&entry)

		if entry.GUID == "" {
			switch {
			case entry.InfoHash != (protocol.ID{}):
				entry.GUID = entry.InfoHash.String()
			case entry.TorrentURL != "":
				entry.GUID = entry.TorrentURL
			default:
				entry.GUID = entry.Title
			}
		}

		if entry.InfoHash != (protocol.ID{}) || entry.MagnetURI != "" || entry.TorrentURL != "" {
			entries = append(entries, entry)
		}
	}

	return entries
}

func parseAtomEntries(atomEntries []atomEntry) []ParsedEntry {
	entries := make([]ParsedEntry, 0, len(atomEntries))

	for _, item := range atomEntries {
		pubTime := parseFeedTime(item.Published)
		if pubTime.IsZero() {
			pubTime = parseFeedTime(item.Updated)
		}

		entry := ParsedEntry{
			GUID:        strings.TrimSpace(item.ID),
			Title:       strings.TrimSpace(item.Title),
			PublishedAt: pubTime,
		}

		for _, link := range item.Links {
			if entry.Size == 0 {
				entry.Size = parseUintString(link.Length)
			}

			applyCandidateURL(&entry, link.Href, link.Type)
		}

		applyCandidateURL(&entry, item.ID, "")
		applyTorznabAttrs(&entry, item.Attrs)

		for _, cat := range item.Categories {
			if !entry.ContentType.Valid {
				if ct := mapCategoryToContentType(cat.Term); ct.Valid {
					entry.ContentType = ct
				} else if ct := mapCategoryToContentType(cat.Label); ct.Valid {
					entry.ContentType = ct
				}
			}
		}

		finalizeParsedEntry(&entry)

		if entry.GUID == "" {
			switch {
			case entry.InfoHash != (protocol.ID{}):
				entry.GUID = entry.InfoHash.String()
			case entry.TorrentURL != "":
				entry.GUID = entry.TorrentURL
			default:
				entry.GUID = entry.Title
			}
		}

		if entry.InfoHash != (protocol.ID{}) || entry.MagnetURI != "" || entry.TorrentURL != "" {
			entries = append(entries, entry)
		}
	}

	return entries
}

func applyCandidateURL(entry *ParsedEntry, rawURL, mimeType string) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "magnet:") {
		if entry.MagnetURI == "" {
			entry.MagnetURI = trimmed
		}

		return
	}

	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return
	}

	lowerType := strings.ToLower(strings.TrimSpace(mimeType))
	isExplicitTorrent := strings.Contains(lowerType, "bittorrent") || strings.Contains(lower, ".torrent")

	if isExplicitTorrent || entry.TorrentURL == "" {
		entry.TorrentURL = trimmed
	}
}

func applyTorznabAttrs(entry *ParsedEntry, attrs []torznabAttr) {
	var peers model.NullUint

	for _, attr := range attrs {
		name := strings.ToLower(strings.TrimSpace(attr.Name))
		val := strings.TrimSpace(attr.Value)

		if name == "" || val == "" {
			continue
		}

		switch name {
		case "magneturl":
			applyCandidateURL(entry, val, "")
		case "infohash":
			if entry.InfoHash == (protocol.ID{}) {
				if parsed, err := protocol.ParseID(val); err == nil {
					entry.InfoHash = parsed
				}
			}
		case "size":
			if parsed := parseUintString(val); parsed > 0 {
				entry.Size = parsed
			}
		case "seeders":
			if parsed, ok := parseUintOK(val); ok {
				entry.Seeders = model.NewNullUint(parsed)
			}
		case "leechers":
			if parsed, ok := parseUintOK(val); ok {
				entry.Leechers = model.NewNullUint(parsed)
			}
		case "peers":
			if parsed, ok := parseUintOK(val); ok {
				peers = model.NewNullUint(parsed)
			}
		case "category":
			if !entry.ContentType.Valid {
				if ct := mapCategoryToContentType(val); ct.Valid {
					entry.ContentType = ct
				}
			}
		case "imdb", "imdbid":
			if !entry.ContentID.Valid {
				imdbID := normalizeIMDBID(val)
				if imdbID != "" {
					entry.ContentSource = model.NewNullString("imdb")
					entry.ContentID = model.NewNullString(imdbID)
				}
			}
		case "tmdbid":
			if !entry.ContentID.Valid && isDigits(val) {
				entry.ContentSource = model.NewNullString("tmdb")
				entry.ContentID = model.NewNullString(val)
			}
		case "tvdbid":
			if !entry.ContentID.Valid && isDigits(val) {
				entry.ContentSource = model.NewNullString("tvdb")
				entry.ContentID = model.NewNullString(val)
			}
		case "tag":
			if err := model.ValidateTagName(val); err == nil {
				entry.Tags = append(entry.Tags, val)
			}
		}
	}

	if !entry.Leechers.Valid && peers.Valid {
		if entry.Seeders.Valid && peers.Uint >= entry.Seeders.Uint {
			entry.Leechers = model.NewNullUint(peers.Uint - entry.Seeders.Uint)
		} else if !entry.Seeders.Valid {
			entry.Leechers = peers
		}
	}
}

func finalizeParsedEntry(entry *ParsedEntry) {
	if entry.MagnetURI != "" {
		if mag, err := importer.ParseMagnetURI(entry.MagnetURI); err == nil {
			if entry.InfoHash == (protocol.ID{}) {
				entry.InfoHash = mag.InfoHash
			}

			if entry.Title == "" && mag.Name != "" {
				entry.Title = mag.Name
			}

			if entry.Size == 0 && mag.Size > 0 {
				entry.Size = mag.Size
			}
		}
	}
}

func normalizeIMDBID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	if strings.HasPrefix(strings.ToLower(trimmed), "tt") && isDigits(trimmed[2:]) {
		return "tt" + trimmed[2:]
	}

	if isDigits(trimmed) {
		return "tt" + trimmed
	}

	return ""
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

func parseUintString(raw string) uint {
	v, ok := parseUintOK(raw)
	if !ok {
		return 0
	}

	return v
}

func parseUintOK(raw string) (uint, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}

	parsed, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil || parsed > math.MaxUint {
		return 0, false
	}

	return uint(parsed), true
}

func parseFeedTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}
	}

	layouts := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC3339,
		time.RFC3339Nano,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02 15:04:05",
	}

	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC()
		}
	}

	return time.Time{}
}

func mapCategoryToContentType(raw string) model.NullContentType {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return model.NullContentType{}
	}

	if id, err := strconv.Atoi(trimmed); err == nil {
		switch {
		case id == 3030:
			return model.NewNullContentType(model.ContentTypeAudiobook)
		case id == 7030:
			return model.NewNullContentType(model.ContentTypeComic)
		case id >= 1000 && id < 2000:
			return model.NewNullContentType(model.ContentTypeGame)
		case id >= 2000 && id < 3000:
			return model.NewNullContentType(model.ContentTypeMovie)
		case id >= 3000 && id < 4000:
			return model.NewNullContentType(model.ContentTypeMusic)
		case id >= 4000 && id < 5000:
			return model.NewNullContentType(model.ContentTypeSoftware)
		case id >= 5000 && id < 6000:
			return model.NewNullContentType(model.ContentTypeTvShow)
		case id >= 6000 && id < 7000:
			return model.NewNullContentType(model.ContentTypeXxx)
		case id >= 7000 && id < 8000:
			return model.NewNullContentType(model.ContentTypeEbook)
		}
	}

	if ct, err := model.ParseContentType(strings.ToLower(trimmed)); err == nil {
		return model.NewNullContentType(ct)
	}

	return model.NullContentType{}
}

// ParseTorrentBytes decodes a .torrent metainfo file into TorrentMeta including non-padding files.
func ParseTorrentBytes(data []byte) (TorrentMeta, error) {
	mi, err := metainfo.Load(bytes.NewReader(data))
	if err != nil {
		return TorrentMeta{}, fmt.Errorf("decode torrent metainfo: %w", err)
	}

	info, err := mi.UnmarshalInfo()
	if err != nil {
		return TorrentMeta{}, fmt.Errorf("unmarshal torrent info dict: %w", err)
	}

	rawHash := mi.HashInfoBytes()

	var infoHash protocol.ID

	copy(infoHash[:], rawHash[:])

	totalLen := info.TotalLength()

	var totalSize uint

	if totalLen > 0 && uint64(totalLen) <= math.MaxUint {
		totalSize = uint(totalLen)
	}

	var files []importer.ItemFile

	if len(info.Files) > 0 {
		files = make([]importer.ItemFile, 0, len(info.Files))

		for _, f := range info.Files {
			if bitmagnetmetainfo.IsPaddingFile(f) {
				continue
			}

			filePath := path.Join(f.BestPath()...)
			if strings.TrimSpace(filePath) == "" {
				continue
			}

			var fileSize uint
			if f.Length > 0 && uint64(f.Length) <= math.MaxUint {
				fileSize = uint(f.Length)
			}

			files = append(files, importer.ItemFile{
				Path: filePath,
				Size: fileSize,
			})
		}
	} else if name := strings.TrimSpace(info.BestName()); name != "" {
		files = []importer.ItemFile{
			{
				Path: name,
				Size: totalSize,
			},
		}
	}

	return TorrentMeta{
		InfoHash: infoHash,
		Name:     strings.TrimSpace(info.BestName()),
		Size:     totalSize,
		Private:  info.Private != nil && *info.Private,
		Files:    files,
	}, nil
}
