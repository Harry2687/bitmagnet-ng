// the listener connection code has been disabled:
// it would rarely be used anyway since a delay is now added to crawler jobs;
// if re-enabled in the future, some work is needed to gracefully handle disconnection

package server

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/handler"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
	"golang.org/x/sync/semaphore"
	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const gcBatchSize = 5000

type server struct {
	stopped     chan struct{}
	stopOnce    sync.Once
	wg          sync.WaitGroup
	pgxPoolWait *sync.WaitGroup
	query       *dao.Query
	handlers    []handler.Handler
	gcInterval  time.Duration
	logger      *zap.SugaredLogger
}

func (s *server) Start(ctx context.Context) (err error) {
	ctx, cancel := context.WithCancel(ctx)

	defer func() {
		if err != nil {
			cancel()
		}
	}()

	for _, h := range s.handlers {
		listenerChan := make(chan pgconn.Notification)
		sh := &serverHandler{
			Handler:      h,
			sem:          semaphore.NewWeighted(int64(h.Concurrency)),
			query:        s.query,
			listenerChan: listenerChan,
			wg:           &s.wg,
			logger:       s.logger.With("queue", h.Queue),
		}

		s.wg.Add(1)

		go func() {
			defer s.wg.Done()
			sh.start(ctx)
		}()
	}

	go func() {
		<-s.stopped
		cancel()
	}()

	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		s.runGarbageCollection(ctx)
	}()

	return nil
}

func (s *server) Stop(ctx context.Context) error {
	s.stopOnce.Do(func() {
		if s.stopped != nil {
			close(s.stopped)
		}
	})

	done := make(chan struct{})

	go func() {
		defer close(done)
		s.wg.Wait()
	}()

	var stopErr error

	select {
	case <-done:
	case <-ctx.Done():
		stopErr = ctx.Err()
	}

	if s.pgxPoolWait != nil {
		s.pgxPoolWait.Done()
	}

	return stopErr
}

func (s *server) runGarbageCollection(ctx context.Context) {
	for {
		s.deleteExpiredJobsBatched(ctx)

		select {
		case <-ctx.Done():
			return
		case <-time.After(s.gcInterval):
			continue
		}
	}
}

func (s *server) deleteExpiredJobsBatched(ctx context.Context) {
	now := time.Now()
	totalDeleted := int64(0)

	for {
		if ctx.Err() != nil {
			return
		}

		res := s.query.QueueJob.WithContext(ctx).UnderlyingDB().Exec(
			`DELETE FROM queue_jobs
WHERE id IN (
	SELECT id
	FROM queue_jobs
	WHERE status IN (?, ?)
		AND ran_at + archival_duration < ?::timestamptz
	LIMIT ?
)`,
			string(model.QueueJobStatusProcessed),
			string(model.QueueJobStatusFailed),
			now,
			gcBatchSize,
		)
		if res.Error != nil {
			s.logger.Errorw("error deleting old queue jobs", "error", res.Error)
			return
		}

		totalDeleted += res.RowsAffected

		if res.RowsAffected < gcBatchSize {
			break
		}
	}

	if totalDeleted > 0 {
		s.logger.Debugw("deleted old queue jobs", "count", totalDeleted)
	}
}

type serverHandler struct {
	handler.Handler
	sem          *semaphore.Weighted
	query        *dao.Query
	listenerChan chan pgconn.Notification
	wg           *sync.WaitGroup
	logger       *zap.SugaredLogger
}

const (
	minLeaseDuration = 2 * time.Minute
	leaseGracePeriod = 30 * time.Second
)

func (h *serverHandler) leaseDuration() time.Duration {
	d := h.JobTimeout + leaseGracePeriod
	if d < minLeaseDuration {
		return minLeaseDuration
	}

	return d
}

func (h *serverHandler) start(ctx context.Context) {
	checkTicker := time.NewTicker(1)
	defer checkTicker.Stop()

	wakeup := make(chan struct{}, 1)

	for {
		select {
		case <-ctx.Done():
			return
		case notification := <-h.listenerChan:
			if semErr := h.sem.Acquire(ctx, 1); semErr != nil {
				return
			}

			job, leaseUntil, claimErr := h.claimJob(ctx, h.query.QueueJob.ID.Eq(notification.Payload))
			if claimErr != nil || job == nil {
				h.sem.Release(1)

				if claimErr != nil {
					h.logger.Errorw("error claiming job", "error", claimErr)
				}

				continue
			}

			h.launchClaimedJob(ctx, job, leaseUntil)
		case <-wakeup:
			checkTicker.Reset(1)
		case <-checkTicker.C:
			if semErr := h.sem.Acquire(ctx, 1); semErr != nil {
				return
			}

			job, leaseUntil, claimErr := h.claimJob(ctx)
			if claimErr != nil {
				h.sem.Release(1)
				h.logger.Errorw("error claiming job", "error", claimErr)
				checkTicker.Reset(h.CheckInterval)

				continue
			}

			if job == nil {
				h.sem.Release(1)
				checkTicker.Reset(h.CheckInterval)

				continue
			}

			// A job was claimed: trigger an immediate check for the next slot so up to
			// h.Concurrency jobs run concurrently whenever a backlog exists.
			select {
			case wakeup <- struct{}{}:
			default:
			}

			checkTicker.Reset(h.CheckInterval)
			h.launchClaimedJob(ctx, job, leaseUntil)
		}
	}
}

func (h *serverHandler) launchClaimedJob(
	ctx context.Context,
	job *model.QueueJob,
	leaseUntil time.Time,
) {
	if h.wg != nil {
		h.wg.Add(1)
	}

	go func() {
		if h.wg != nil {
			defer h.wg.Done()
		}

		defer h.sem.Release(1)
		_, _ = h.executeClaimedJob(ctx, job, leaseUntil)
	}()
}

func (h *serverHandler) claimJobQuery(
	ctx context.Context,
	tx *dao.Query,
	now time.Time,
	conds ...gen.Condition,
) dao.IQueueJobDo {
	return tx.QueueJob.WithContext(ctx).Where(
		append(
			conds,
			tx.QueueJob.Queue.Eq(h.Queue),
			tx.QueueJob.Status.In(
				string(model.QueueJobStatusPending),
				string(model.QueueJobStatusRetry),
			),
			tx.QueueJob.RunAfter.Lte(now),
		)...,
	).Order(
		tx.QueueJob.Status.Eq(string(model.QueueJobStatusRetry)),
		tx.QueueJob.Priority,
		tx.QueueJob.RunAfter,
		tx.QueueJob.ID,
	).Clauses(clause.Locking{
		Strength: "UPDATE",
		Options:  "SKIP LOCKED",
	})
}

func (h *serverHandler) claimJob(
	ctx context.Context,
	conds ...gen.Condition,
) (*model.QueueJob, time.Time, error) {
	var (
		claimed    *model.QueueJob
		leaseUntil time.Time
	)

	err := h.query.Transaction(func(tx *dao.Query) error {
		now := time.Now()

		job, findErr := h.claimJobQuery(ctx, tx, now, conds...).Take()
		if findErr != nil {
			if errors.Is(findErr, gorm.ErrRecordNotFound) {
				return nil
			}

			return findErr
		}

		if job.Status == model.QueueJobStatusPending {
			// Transition to retry on claim so a worker crash before completion counts
			// toward MaxRetries when the lease expires.
			job.Status = model.QueueJobStatusRetry
		} else {
			if job.Retries >= job.MaxRetries {
				job.Status = model.QueueJobStatusFailed
				job.RanAt = sql.NullTime{Time: now, Valid: true}
				job.Error = model.NewNullString("job exceeded maximum retries after lease expiration")

				if _, failErr := tx.QueueJob.WithContext(ctx).
					Where(tx.QueueJob.ID.Eq(job.ID)).
					Select(
						tx.QueueJob.Status,
						tx.QueueJob.Retries,
						tx.QueueJob.RanAt,
						tx.QueueJob.Error,
					).
					Updates(job); failErr != nil {
					return failErr
				}

				return nil
			}

			job.Retries++
		}

		// Lease the job by pushing run_after ahead of the job timeout so no other worker claims it,
		// while ensuring crashed workers' jobs are automatically reclaimed once the lease expires.
		leaseUntil = now.Add(h.leaseDuration())
		job.RunAfter = leaseUntil

		if _, updateErr := tx.QueueJob.WithContext(ctx).
			Where(tx.QueueJob.ID.Eq(job.ID)).
			Select(
				tx.QueueJob.Status,
				tx.QueueJob.Retries,
				tx.QueueJob.RunAfter,
			).
			Updates(job); updateErr != nil {
			return updateErr
		}

		claimed = job

		return nil
	})

	return claimed, leaseUntil, err
}

func (h *serverHandler) executeClaimedJob(
	ctx context.Context,
	job *model.QueueJob,
	leaseUntil time.Time,
) (processed bool, err error) {
	var jobErr error
	if job.Deadline.Valid && job.Deadline.Time.Before(time.Now()) {
		jobErr = ErrJobExceededDeadline

		h.logger.Debugw("job deadline is in the past, skipping", "job_id", job.ID)
	} else {
		// execute the queue handler outside of any database transaction
		jobErr = handler.Exec(ctx, h.Handler, *job)
	}

	job.RanAt = sql.NullTime{Time: time.Now(), Valid: true}

	if jobErr != nil {
		h.logJobFailure(job, jobErr)

		if job.Retries < job.MaxRetries {
			job.Status = model.QueueJobStatusRetry
			job.RunAfter = queue.CalculateBackoff(job.Retries)
		} else {
			job.Status = model.QueueJobStatusFailed
		}

		job.Error = model.NewNullString(jobErr.Error())
	} else {
		job.Status = model.QueueJobStatusProcessed
		processed = true
	}

	// Persist final status using a fresh background-derived context if the parent context was canceled
	// during shutdown, so completed work is recorded cleanly. Guard on the lease timestamp so a
	// slow worker whose lease expired cannot overwrite a newer worker's result.
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	info, err := h.query.QueueJob.WithContext(updateCtx).
		Where(
			h.query.QueueJob.ID.Eq(job.ID),
			h.query.QueueJob.RunAfter.Eq(leaseUntil),
		).
		Select(
			h.query.QueueJob.Status,
			h.query.QueueJob.Retries,
			h.query.QueueJob.RunAfter,
			h.query.QueueJob.RanAt,
			h.query.QueueJob.Error,
		).
		Updates(job)

	switch {
	case err != nil:
		h.logger.Errorw("error handling job", "error", err)
	case info.RowsAffected == 0:
		h.logger.Warnw("skipped final job update because lease was lost", "job_id", job.ID)
	case processed:
		h.logger.Debugw("job processed", "job_id", job.ID)
	}

	return
}

func (h *serverHandler) logJobFailure(job *model.QueueJob, jobErr error) {
	if handler.IsTransient(jobErr) {
		if job.Retries < job.MaxRetries {
			h.logger.Debugw(
				"job failed (transient, will retry)",
				"job_id", job.ID,
				"retries", job.Retries,
				"max_retries", job.MaxRetries,
				"error", jobErr,
			)
		} else {
			h.logger.Warnw(
				"job failed after retries",
				"job_id", job.ID,
				"retries", job.Retries,
				"max_retries", job.MaxRetries,
				"error", jobErr,
			)
		}

		return
	}

	h.logger.Errorw("job failed", "job_id", job.ID, "error", jobErr)
}

var ErrJobExceededDeadline = errors.New("the job did not complete before its deadline")
