package export

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

const maxScannerLineBytes = 16 << 20

// RestoreOptions controls streaming restore behavior.
type RestoreOptions struct {
	SkipContents bool
	Reclassify   bool
	BatchSize    int
}

// RestoreSummary reports imported record counts and watermark metadata.
type RestoreSummary struct {
	Counts    map[string]int
	NextSince *time.Time
}

// Restore ingests an NDJSON (or gzip-compressed NDJSON) export stream into sink.
func Restore(ctx context.Context, src io.Reader, sink Sink, opts RestoreOptions) (RestoreSummary, error) {
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}

	br := bufio.NewReaderSize(src, 64*1024)
	reader := io.Reader(br)

	if peek, err := br.Peek(2); err == nil && len(peek) == 2 && peek[0] == 0x1f && peek[1] == 0x8b {
		gz, gzErr := gzip.NewReader(br)
		if gzErr != nil {
			return RestoreSummary{}, fmt.Errorf("open gzip stream: %w", gzErr)
		}

		defer func() {
			_ = gz.Close()
		}()

		reader = gz
	}

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxScannerLineBytes)

	counts := map[string]int{
		string(RecordTypeMetadataSource):    0,
		string(RecordTypeContentCollection): 0,
		string(RecordTypeContent):           0,
		string(RecordTypeTorrentSource):     0,
		string(RecordTypeTorrent):           0,
		string(RecordTypeTorrentContent):    0,
	}

	var (
		metaSources    []model.MetadataSource
		collections    []model.ContentCollection
		contents       []ContentRecord
		torrentSources []model.TorrentSource
		torrents       []TorrentRecord
		torrentContent []TorrentContentRecord
		reclassifyIDs  []protocol.ID
		nextSince      *time.Time
	)

	flushAll := func() error {
		if len(metaSources) > 0 {
			if err := sink.UpsertMetadataSources(ctx, metaSources); err != nil {
				return err
			}

			metaSources = metaSources[:0]
		}

		if len(collections) > 0 {
			if err := sink.UpsertContentCollections(ctx, collections); err != nil {
				return err
			}

			collections = collections[:0]
		}

		if len(contents) > 0 {
			if err := sink.UpsertContents(ctx, contents); err != nil {
				return err
			}

			contents = contents[:0]
		}

		if len(torrentSources) > 0 {
			if err := sink.UpsertTorrentSources(ctx, torrentSources); err != nil {
				return err
			}

			torrentSources = torrentSources[:0]
		}

		if len(torrents) > 0 {
			if err := sink.UpsertTorrents(ctx, torrents); err != nil {
				return err
			}

			torrents = torrents[:0]
		}

		if len(torrentContent) > 0 {
			if err := sink.UpsertTorrentContents(ctx, torrentContent); err != nil {
				return err
			}

			torrentContent = torrentContent[:0]
		}

		if len(reclassifyIDs) > 0 {
			if err := sink.EnqueueReclassify(ctx, reclassifyIDs); err != nil {
				return err
			}

			reclassifyIDs = reclassifyIDs[:0]
		}

		return nil
	}

	lineNum := 0

	for scanner.Scan() {
		if ctx.Err() != nil {
			return RestoreSummary{}, ctx.Err()
		}

		lineNum++
		line := strings.TrimSpace(scanner.Text())

		if line == "" {
			continue
		}

		var env Envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			return RestoreSummary{}, fmt.Errorf("decode line %d: %w", lineNum, err)
		}

		switch env.Type {
		case RecordTypeManifest:
			var manifest Manifest
			if err := json.Unmarshal(env.Data, &manifest); err != nil {
				return RestoreSummary{}, fmt.Errorf("decode manifest on line %d: %w", lineNum, err)
			}

			if manifest.FormatVersion > FormatVersion {
				return RestoreSummary{}, fmt.Errorf(
					"unsupported export format version %d (max supported %d)",
					manifest.FormatVersion,
					FormatVersion,
				)
			}
		case RecordTypeMetadataSource:
			var item model.MetadataSource
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf(
					"decode metadata_source on line %d: %w",
					lineNum,
					err,
				)
			}

			metaSources = append(metaSources, item)
			counts[string(RecordTypeMetadataSource)]++

			if len(metaSources) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeContentCollection:
			var item model.ContentCollection
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf(
					"decode content_collection on line %d: %w",
					lineNum,
					err,
				)
			}

			collections = append(collections, item)
			counts[string(RecordTypeContentCollection)]++

			if len(collections) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeContent:
			var item ContentRecord
			//nolint:musttag // nested custom unmarshalers
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf("decode content on line %d: %w", lineNum, err)
			}

			contents = append(contents, item)
			counts[string(RecordTypeContent)]++

			if len(contents) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeTorrentSource:
			var item model.TorrentSource
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf(
					"decode torrent_source on line %d: %w",
					lineNum,
					err,
				)
			}

			torrentSources = append(torrentSources, item)
			counts[string(RecordTypeTorrentSource)]++

			if len(torrentSources) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeTorrent:
			var item TorrentRecord
			//nolint:musttag // nested custom unmarshalers
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf("decode torrent on line %d: %w", lineNum, err)
			}

			torrents = append(torrents, item)
			counts[string(RecordTypeTorrent)]++

			if opts.Reclassify {
				reclassifyIDs = append(reclassifyIDs, item.InfoHash)
			}

			if len(torrents) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeTorrentContent:
			if opts.SkipContents {
				continue
			}

			var item TorrentContentRecord
			//nolint:musttag // nested custom unmarshalers
			if err := json.Unmarshal(env.Data, &item); err != nil {
				return RestoreSummary{}, fmt.Errorf(
					"decode torrent_content on line %d: %w",
					lineNum,
					err,
				)
			}

			torrentContent = append(torrentContent, item)
			counts[string(RecordTypeTorrentContent)]++

			if len(torrentContent) >= batchSize {
				if err := flushAll(); err != nil {
					return RestoreSummary{}, err
				}
			}
		case RecordTypeWatermark:
			var wm Watermark
			if err := json.Unmarshal(env.Data, &wm); err != nil {
				return RestoreSummary{}, fmt.Errorf("decode watermark on line %d: %w", lineNum, err)
			}

			if !wm.NextSince.IsZero() {
				t := wm.NextSince.UTC()
				nextSince = &t
			}
		default:
			return RestoreSummary{}, fmt.Errorf(
				"unknown export record type %q on line %d",
				env.Type,
				lineNum,
			)
		}
	}

	if err := scanner.Err(); err != nil {
		if !errors.Is(err, io.EOF) {
			return RestoreSummary{}, fmt.Errorf("scan export stream: %w", err)
		}
	}

	if err := flushAll(); err != nil {
		return RestoreSummary{}, err
	}

	return RestoreSummary{
		Counts:    counts,
		NextSince: nextSince,
	}, nil
}
