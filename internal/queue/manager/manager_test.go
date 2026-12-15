package manager

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newMockManager(t *testing.T) (manager, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	return manager{
		dao: dao.Use(db),
		db:  db,
	}, mock
}

func TestPurgeJobs(t *testing.T) {
	t.Parallel()

	t.Run("truncates queue_jobs when filters are empty", func(t *testing.T) {
		t.Parallel()

		mgr, mock := newMockManager(t)
		mock.ExpectExec("TRUNCATE TABLE queue_jobs;").
			WillReturnResult(sqlmock.NewResult(0, 0))

		require.NoError(t, mgr.PurgeJobs(t.Context(), PurgeJobsRequest{}))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("deletes filtered queue_jobs when queues or statuses are specified", func(t *testing.T) {
		t.Parallel()

		mgr, mock := newMockManager(t)
		mock.ExpectExec(
			`DELETE FROM "queue_jobs" WHERE "queue_jobs"\."queue" IN \(\$1,\$2\) AND "queue_jobs"\."status" = \$3`,
		).
			WithArgs("process_torrent", "fetch_metadata", "failed").
			WillReturnResult(sqlmock.NewResult(0, 3))

		err := mgr.PurgeJobs(t.Context(), PurgeJobsRequest{
			Queues:   []string{"process_torrent", "fetch_metadata"},
			Statuses: []model.QueueJobStatus{model.QueueJobStatusFailed},
		})
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestEnqueueReprocessTorrentsBatch(t *testing.T) {
	t.Parallel()

	mgr, mock := newMockManager(t)
	mock.ExpectBegin()
	mock.ExpectExec("TRUNCATE TABLE queue_jobs;").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`INSERT INTO "queue_jobs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("job-1"))
	mock.ExpectCommit()

	err := mgr.EnqueueReprocessTorrentsBatch(t.Context(), EnqueueReprocessTorrentsBatchRequest{
		Purge:               true,
		ApisDisabled:        true,
		LocalSearchDisabled: true,
		ChunkSize:           500,
		BatchSize:           100,
		Orphans:             true,
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
