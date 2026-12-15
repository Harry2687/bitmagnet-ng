package exportcmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/export"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/urfave/cli/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type Params struct {
	fx.In
	DB     lazy.Lazy[*gorm.DB]
	Dao    lazy.Lazy[*dao.Query]
	Logger *zap.SugaredLogger
}

type Result struct {
	fx.Out
	ExportCommand  *cli.Command `group:"commands"`
	RestoreCommand *cli.Command `group:"commands"`
}

func New(p Params) Result {
	return Result{
		ExportCommand:  newExportCommand(p),
		RestoreCommand: newRestoreCommand(p),
	}
}

func newExportCommand(p Params) *cli.Command {
	return &cli.Command{
		Name:  "export",
		Usage: "Stream a full or incremental catalog export as NDJSON (optionally gzip-compressed)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "output file path (defaults to stdout; .gz suffix enables gzip automatically)",
			},
			&cli.StringFlag{
				Name:  "since",
				Usage: "export records updated at or after this RFC3339 timestamp",
			},
			&cli.StringFlag{
				Name:  "watermarkFile",
				Usage: "read previous watermark if --since is unset and write next watermark after export",
			},
			&cli.BoolFlag{
				Name:  "gzip",
				Usage: "compress export output with gzip",
			},
			&cli.BoolFlag{
				Name:  "includeContents",
				Value: true,
				Usage: "include torrent_contents classification rows in export",
			},
			&cli.BoolFlag{
				Name:  "includePieces",
				Value: false,
				Usage: "include torrent_pieces binary data in export",
			},
			&cli.IntFlag{
				Name:  "batchSize",
				Value: 200,
				Usage: "number of rows fetched per cursor batch",
			},
		},
		Action: func(c *cli.Context) error {
			db, err := p.DB.Get()
			if err != nil {
				return err
			}

			q, err := p.Dao.Get()
			if err != nil {
				return err
			}

			since, err := resolveSince(c.String("since"), c.String("watermarkFile"))
			if err != nil {
				return err
			}

			outputPath := strings.TrimSpace(c.String("output"))
			useGzip := c.Bool("gzip") || strings.HasSuffix(strings.ToLower(outputPath), ".gz")

			var dst io.Writer = os.Stdout

			if outputPath != "" && outputPath != "-" {
				if mkErr := os.MkdirAll(filepath.Dir(outputPath), 0o750); mkErr != nil {
					return fmt.Errorf("create output directory: %w", mkErr)
				}

				f, createErr := os.Create(outputPath)
				if createErr != nil {
					return fmt.Errorf("create output file: %w", createErr)
				}

				defer func() {
					_ = f.Close()
				}()

				dst = f
			}

			backend := export.NewGormBackend(db, q)

			summary, err := export.Export(c.Context, backend, dst, export.Options{
				Since:           since,
				Gzip:            useGzip,
				IncludeContents: c.Bool("includeContents"),
				IncludePieces:   c.Bool("includePieces"),
				BatchSize:       c.Int("batchSize"),
			})
			if err != nil {
				return err
			}

			if wmFile := strings.TrimSpace(c.String("watermarkFile")); wmFile != "" {
				if err := writeWatermarkFile(wmFile, summary.NextSince); err != nil {
					return err
				}
			}

			p.Logger.Infow(
				"database export complete",
				"counts", summary.Counts,
				"nextSince", summary.NextSince.Format(time.RFC3339Nano),
			)

			return nil
		},
	}
}

func newRestoreCommand(p Params) *cli.Command {
	return &cli.Command{
		Name:  "restore",
		Usage: "Import a full or incremental NDJSON catalog export (auto-detects gzip)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "input",
				Aliases: []string{"i"},
				Usage:   "input file path (defaults to stdin)",
			},
			&cli.BoolFlag{
				Name:  "skipContents",
				Value: false,
				Usage: "skip importing torrent_contents classification rows",
			},
			&cli.BoolFlag{
				Name:  "reclassify",
				Value: false,
				Usage: "enqueue classification jobs for imported torrents",
			},
			&cli.IntFlag{
				Name:  "batchSize",
				Value: 200,
				Usage: "number of records upserted per batch",
			},
		},
		Action: func(c *cli.Context) error {
			db, err := p.DB.Get()
			if err != nil {
				return err
			}

			q, err := p.Dao.Get()
			if err != nil {
				return err
			}

			var src io.Reader = os.Stdin

			inputPath := strings.TrimSpace(c.String("input"))
			if inputPath != "" && inputPath != "-" {
				f, openErr := os.Open(inputPath)
				if openErr != nil {
					return fmt.Errorf("open input file: %w", openErr)
				}

				defer func() {
					_ = f.Close()
				}()

				src = f
			}

			backend := export.NewGormBackend(db, q)

			summary, err := export.Restore(c.Context, src, backend, export.RestoreOptions{
				SkipContents: c.Bool("skipContents"),
				Reclassify:   c.Bool("reclassify"),
				BatchSize:    c.Int("batchSize"),
			})
			if err != nil {
				return err
			}

			p.Logger.Infow("database restore complete", "counts", summary.Counts)

			return nil
		},
	}
}

func resolveSince(sinceFlag, watermarkFile string) (*time.Time, error) {
	trimmed := strings.TrimSpace(sinceFlag)
	if trimmed != "" {
		t, err := time.Parse(time.RFC3339Nano, trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid --since timestamp %q (expected RFC3339): %w", trimmed, err)
		}

		u := t.UTC()

		return &u, nil
	}

	wmPath := strings.TrimSpace(watermarkFile)
	if wmPath == "" {
		return nil, nil //nolint:nilnil // nil *time.Time represents a full export without cursor.
	}

	raw, err := os.ReadFile(wmPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil //nolint:nilnil // Missing watermark file triggers an initial full export.
		}

		return nil, fmt.Errorf("read watermark file: %w", err)
	}

	content := strings.TrimSpace(string(raw))
	if content == "" {
		return nil, nil //nolint:nilnil // Empty watermark file triggers a full export.
	}

	t, err := time.Parse(time.RFC3339Nano, content)
	if err != nil {
		return nil, fmt.Errorf("parse watermark file %q: %w", wmPath, err)
	}

	u := t.UTC()

	return &u, nil
}

func writeWatermarkFile(path string, watermark time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create watermark directory: %w", err)
	}

	tmpPath := path + ".tmp"
	data := []byte(watermark.UTC().Format(time.RFC3339Nano) + "\n")

	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return fmt.Errorf("write temporary watermark file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace watermark file: %w", err)
	}

	return nil
}
