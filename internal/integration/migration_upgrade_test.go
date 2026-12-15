//go:build integration

package integration

import (
	"context"
	"database/sql"
	"encoding/hex"
	"testing"
	"time"

	migrationssql "github.com/bitmagnet-ng/bitmagnet-ng/migrations"
	goose "github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:paralleltest // goose stores global base FS and dialect configuration
func TestMigrationUpgradeFromV010(t *testing.T) {
	cfg, dbName := createScratchDB(t, "bitmagnet_mig")

	db, err := sql.Open("pgx", cfg.dsn(dbName))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	goose.SetBaseFS(migrationssql.FS)
	require.NoError(t, goose.SetDialect("postgres"))

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	// Establish the upstream v0.10.x baseline schema (through migration 00020).
	require.NoError(t, goose.UpToContext(ctx, db, ".", 20))

	version, err := goose.GetDBVersionContext(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, int64(20), version)

	infoHash, err := hex.DecodeString("0123456789abcdef0123456789abcdef01234567")
	require.NoError(t, err)

	seedV010Data(ctx, t, db, infoHash)

	// Upgrade through all current migrations (00021..00030).
	require.NoError(t, goose.UpContext(ctx, db, "."))

	version, err = goose.GetDBVersionContext(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, int64(30), version)

	verifyTorrentFilesPrimaryKey(ctx, t, db)
	verifyPreservedSeedData(ctx, t, db, infoHash)
	verifyNewTablesPresent(ctx, t, db)

	// Subsequent runs must be idempotent no-ops.
	require.NoError(t, goose.UpContext(ctx, db, "."))

	version, err = goose.GetDBVersionContext(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, int64(30), version)
}

func seedV010Data(ctx context.Context, t *testing.T, db *sql.DB, infoHash []byte) {
	t.Helper()

	now := time.Now().UTC().Truncate(time.Second)

	_, err := db.ExecContext(ctx, `
		INSERT INTO torrents (info_hash, name, size, private, files_status, files_count, created_at, updated_at)
		VALUES ($1, $2, $3, false, 'multi', 2, $4, $4)
	`, infoHash, "Example.Movie.2024.1080p.BluRay", 4294967296, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO torrent_files (info_hash, index, path, size, created_at, updated_at)
		VALUES ($1, 0, 'Example.Movie.2024.1080p.BluRay/movie.mkv', 4294900000, $2, $2),
		       ($1, 1, 'Example.Movie.2024.1080p.BluRay/subtitles.srt', 67296, $2, $2)
	`, infoHash, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO torrents_torrent_sources (
			source, info_hash, import_id, seeders, leechers, published_at, created_at, updated_at
		)
		VALUES ('dht', $1, 'v010-import', 42, 7, $2, $2, $2)
	`, infoHash, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO content (
			type, source, id, title, release_date, release_year, adult,
			original_language, original_title, overview, runtime, popularity,
			vote_average, vote_count, tsv, created_at, updated_at
		)
		VALUES (
			'movie', 'tmdb', '550', 'Example Movie', '2024-05-01', 2024, false,
			'en', 'Example Movie', 'Seeded v0.10.x movie overview.', 120, 99.5,
			8.4, 1500, to_tsvector('simple', 'Example Movie 2024'), $1, $1
		)
	`, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO torrent_contents (
			info_hash, content_type, content_source, content_id, languages, episodes,
			video_resolution, video_source, video_codec, release_group, tsv,
			seeders, leechers, published_at, size, files_count, created_at, updated_at
		)
		VALUES (
			$1, 'movie', 'tmdb', '550', '["en"]'::jsonb, null,
			'V1080p', 'BluRay', 'x264', 'GROUP', to_tsvector('simple', 'Example Movie 2024 1080p'),
			42, 7, $2, 4294967296, 2, $2, $2
		)
	`, infoHash, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO torrent_tags (info_hash, name, created_at, updated_at)
		VALUES ($1, 'verified-v10', $2, $2)
	`, infoHash, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO queue_jobs (
			fingerprint, queue, status, payload, retries, max_retries,
			priority, run_after, archival_duration, created_at
		)
		VALUES (
			'v010-seed-job', 'process_torrent', 'processed', '{}'::jsonb, 0, 3,
			0, $1, interval '7 days', $1
		)
	`, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO key_values (key, value, created_at, updated_at)
		VALUES ('v010_seed_key', 'v010_seed_value', $1, $1)
	`, now)
	require.NoError(t, err)
}

func verifyTorrentFilesPrimaryKey(ctx context.Context, t *testing.T, db *sql.DB) {
	t.Helper()

	rows, err := db.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_constraint c
		JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
		WHERE c.conrelid = 'torrent_files'::regclass
		  AND c.contype = 'p'
		ORDER BY k.ord
	`)
	require.NoError(t, err)
	defer rows.Close()

	var cols []string

	for rows.Next() {
		var col string

		require.NoError(t, rows.Scan(&col))
		cols = append(cols, col)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"info_hash", "index"}, cols)
}

func verifyPreservedSeedData(ctx context.Context, t *testing.T, db *sql.DB, infoHash []byte) {
	t.Helper()

	var name string
	err := db.QueryRowContext(ctx, `SELECT name FROM torrents WHERE info_hash = $1`, infoHash).Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "Example.Movie.2024.1080p.BluRay", name)

	var fileCount int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM torrent_files WHERE info_hash = $1`, infoHash).
		Scan(&fileCount)
	require.NoError(t, err)
	assert.Equal(t, 2, fileCount)

	var seeders int
	err = db.QueryRowContext(
		ctx,
		`SELECT seeders FROM torrent_contents WHERE info_hash = $1 AND content_id = '550'`,
		infoHash,
	).Scan(&seeders)
	require.NoError(t, err)
	assert.Equal(t, 42, seeders)

	var tag string
	err = db.QueryRowContext(ctx, `SELECT name FROM torrent_tags WHERE info_hash = $1`, infoHash).Scan(&tag)
	require.NoError(t, err)
	assert.Equal(t, "verified-v10", tag)

	var kv string
	err = db.QueryRowContext(ctx, `SELECT value FROM key_values WHERE key = 'v010_seed_key'`).Scan(&kv)
	require.NoError(t, err)
	assert.Equal(t, "v010_seed_value", kv)
}

func verifyNewTablesPresent(ctx context.Context, t *testing.T, db *sql.DB) {
	t.Helper()

	tables := []string{
		"saved_searches",
		"auth_users",
		"auth_api_keys",
		"import_batches",
		"rss_feeds",
		"prowlarr_indexer_state",
	}

	for _, table := range tables {
		var regclass sql.NullString
		err := db.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, table).Scan(&regclass)
		require.NoError(t, err)
		assert.True(t, regclass.Valid, "expected table %s to exist after migration", table)
	}
}
