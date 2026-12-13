package export

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

const defaultBatchSize = 200

// Options configures an incremental streaming database export.
type Options struct {
	Since           *time.Time
	Gzip            bool
	IncludeContents bool
	IncludePieces   bool
	BatchSize       int
}

// Summary reports exported entity counts and the next incremental cursor watermark.
type Summary struct {
	ExportedAt time.Time
	NextSince  time.Time
	Counts     map[string]int
}

// Export streams catalog records in FK-safe order as NDJSON (optionally gzip-compressed).
func Export(ctx context.Context, src Source, dst io.Writer, opts Options) (Summary, error) {
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}

	var (
		out = dst
		gz  *gzip.Writer
	)

	if opts.Gzip {
		gz = gzip.NewWriter(dst)
		out = gz
	}

	bw := bufio.NewWriterSize(out, 64*1024)
	exportedAt := time.Now().UTC()
	maxUpdatedAt := time.Time{}

	counts := map[string]int{
		string(RecordTypeMetadataSource):    0,
		string(RecordTypeContentCollection): 0,
		string(RecordTypeContent):           0,
		string(RecordTypeTorrentSource):     0,
		string(RecordTypeTorrent):           0,
		string(RecordTypeTorrentContent):    0,
	}

	writeRecord := func(recType RecordType, payload any) error {
		raw, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", recType, err)
		}

		env := Envelope{
			Type: recType,
			Data: raw,
		}

		line, err := json.Marshal(env)
		if err != nil {
			return fmt.Errorf("marshal envelope %s: %w", recType, err)
		}

		if _, err := bw.Write(line); err != nil {
			return err
		}

		return bw.WriteByte('\n')
	}

	trackTime := func(t time.Time) {
		if t.After(maxUpdatedAt) {
			maxUpdatedAt = t.UTC()
		}
	}

	if err := writeRecord(RecordTypeManifest, Manifest{
		FormatVersion:   FormatVersion,
		ExportedAt:      exportedAt,
		Since:           opts.Since,
		IncludeContents: opts.IncludeContents,
		IncludePieces:   opts.IncludePieces,
	}); err != nil {
		return Summary{}, err
	}

	metadataSources, err := src.ListMetadataSources(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("export metadata_sources: %w", err)
	}

	for _, ms := range metadataSources {
		if err := writeRecord(RecordTypeMetadataSource, ms); err != nil {
			return Summary{}, err
		}

		counts[string(RecordTypeMetadataSource)]++
	}

	collections, err := src.ListContentCollections(ctx, opts.Since)
	if err != nil {
		return Summary{}, fmt.Errorf("export content_collections: %w", err)
	}

	for _, col := range collections {
		if err := writeRecord(RecordTypeContentCollection, col); err != nil {
			return Summary{}, err
		}

		trackTime(col.UpdatedAt)

		counts[string(RecordTypeContentCollection)]++
	}

	var contentCursor ContentCursor

	for {
		if ctx.Err() != nil {
			return Summary{}, ctx.Err()
		}

		batch, nextCursor, listErr := src.ListContentBatch(ctx, opts.Since, contentCursor, batchSize)
		if listErr != nil {
			return Summary{}, fmt.Errorf("export content: %w", listErr)
		}

		if len(batch) == 0 {
			break
		}

		for _, rec := range batch {
			if err := writeRecord(RecordTypeContent, rec); err != nil {
				return Summary{}, err
			}

			trackTime(rec.UpdatedAt)

			counts[string(RecordTypeContent)]++
		}

		if len(batch) < batchSize {
			break
		}

		contentCursor = nextCursor
	}

	torrentSources, err := src.ListTorrentSources(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("export torrent_sources: %w", err)
	}

	for _, ts := range torrentSources {
		if err := writeRecord(RecordTypeTorrentSource, ts); err != nil {
			return Summary{}, err
		}

		counts[string(RecordTypeTorrentSource)]++
	}

	var torrentCursor TorrentCursor

	for {
		if ctx.Err() != nil {
			return Summary{}, ctx.Err()
		}

		batch, nextCursor, listErr := src.ListTorrentBatch(
			ctx,
			opts.Since,
			opts.IncludePieces,
			torrentCursor,
			batchSize,
		)
		if listErr != nil {
			return Summary{}, fmt.Errorf("export torrents: %w", listErr)
		}

		if len(batch) == 0 {
			break
		}

		for _, rec := range batch {
			if err := writeRecord(RecordTypeTorrent, rec); err != nil {
				return Summary{}, err
			}

			trackTime(rec.UpdatedAt)

			counts[string(RecordTypeTorrent)]++
		}

		if len(batch) < batchSize {
			break
		}

		torrentCursor = nextCursor
	}

	if opts.IncludeContents {
		var tcCursor TorrentContentCursor

		for {
			if ctx.Err() != nil {
				return Summary{}, ctx.Err()
			}

			batch, nextCursor, listErr := src.ListTorrentContentBatch(ctx, opts.Since, tcCursor, batchSize)
			if listErr != nil {
				return Summary{}, fmt.Errorf("export torrent_contents: %w", listErr)
			}

			if len(batch) == 0 {
				break
			}

			for _, rec := range batch {
				if err := writeRecord(RecordTypeTorrentContent, rec); err != nil {
					return Summary{}, err
				}

				trackTime(rec.UpdatedAt)

				counts[string(RecordTypeTorrentContent)]++
			}

			if len(batch) < batchSize {
				break
			}

			tcCursor = nextCursor
		}
	}

	nextSince := exportedAt
	if !maxUpdatedAt.IsZero() && maxUpdatedAt.After(exportedAt) {
		nextSince = maxUpdatedAt
	}

	if err := writeRecord(RecordTypeWatermark, Watermark{
		NextSince: nextSince,
		Counts:    counts,
	}); err != nil {
		return Summary{}, err
	}

	if err := bw.Flush(); err != nil {
		return Summary{}, err
	}

	if gz != nil {
		if err := gz.Close(); err != nil {
			return Summary{}, err
		}
	}

	return Summary{
		ExportedAt: exportedAt,
		NextSince:  nextSince,
		Counts:     counts,
	}, nil
}
