package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/netresearch/go-cron"

	"umix/internal/job"
	"umix/internal/logger"
	"umix/internal/repository"
)

var (
	ErrSchedulerRunning = errors.New(
		"scheduler running, can't accept new schedules",
	)
)

type jobDispatcher interface {
	Dispatch(
		ctx context.Context,
		job job.Job,
		opts job.DispatchOptions,
	) error
}

type jobSchedulesRepository interface {
	GetLastRun(
		ctx context.Context,
		scheduleKey string,
	) (time.Time, error)
	SetLastRun(
		ctx context.Context,
		scheduleKey string,
		lastRun time.Time,
		ttl time.Duration,
	) error
}

// cronEngine represents *cron.Cron.
type cronEngine interface {
	Start()
	Stop() context.Context
	IsRunning() bool
	AddJob(
		spec string,
		cmd cron.Job,
		opts ...cron.JobOption,
	) (cron.EntryID, error)
}

// CronScheduler dispatches jobs on a cron-based schedule.
//
// It does not execute jobs per se, unless the underlying
// dispatcher uses something like job.ImmediateBackend.
type CronScheduler struct {
	log           *slog.Logger
	cron          cronEngine
	jobDispatcher jobDispatcher
	schedulesRepo jobSchedulesRepository
}

func NewCronScheduler(
	log *slog.Logger,
	cron cronEngine,
	jobDispatcher jobDispatcher,
	schedulesRepo jobSchedulesRepository,
) *CronScheduler {
	return &CronScheduler{
		log:           log,
		cron:          cron,
		jobDispatcher: jobDispatcher,
		schedulesRepo: schedulesRepo,
	}
}

// Start starts the cron scheduler in the background.
// It's supposed be started only once.
func (s *CronScheduler) Start() {
	s.cron.Start()
}

// Stop stops the cron engine and waits for running jobs to complete.
func (s *CronScheduler) Stop(ctx context.Context) {
	waitJobsCtx := s.cron.Stop()

	select {
	case <-ctx.Done():
	case <-waitJobsCtx.Done():
	}
}

const defaultCatchUpPeriod = 10 * time.Minute

type CronScheduleOptions struct {
	DispatchOptions job.DispatchOptions
	CatchUpPeriod   time.Duration
}

// Schedule registers a cron-based trigger for a job.
//
// Schedules are static and are expected to be (re)registered
// on every application startup.
//
// A single catch-up run will occur if a scheduled execution
// was missed (e.g. due to a service restart).
//
// Note: schedule uniqueness is defined by the job key and
// the schedule string. The job payload is not considered.
func (s *CronScheduler) Schedule( //nolint:funlen
	ctx context.Context,
	schedule string,
	jobPayload job.Job,
	opts CronScheduleOptions,
) error {
	if s.cron.IsRunning() {
		return ErrSchedulerRunning
	}

	jobKey := jobPayload.Key()
	scheduleKey := fmt.Sprintf("%s:%s", jobKey, schedule)

	cronJob := cron.FuncJobWithContext(func(ctx context.Context) {
		traceID := logger.NewTraceID()
		traceIDCtx := logger.ContextWithTraceID(ctx, traceID)

		log := s.log.With(
			slog.String("job", string(jobKey)),
			slog.String("schedule", schedule),
		)

		log.InfoContext(
			traceIDCtx,
			"schedule triggered, dispatching a job",
		)

		err := s.schedulesRepo.SetLastRun(
			traceIDCtx,
			scheduleKey,
			time.Now(),
			defaultCatchUpPeriod,
		)
		if err != nil {
			log.ErrorContext(
				traceIDCtx,
				"error storing schedule last run",
				logger.ErrorAttr(err),
			)
		}

		err = s.jobDispatcher.Dispatch(
			traceIDCtx,
			jobPayload,
			opts.DispatchOptions,
		)
		if err != nil {
			log.ErrorContext(
				traceIDCtx,
				"error dispatching cron job",
				logger.ErrorAttr(err),
			)
		}
	})

	lastRun, err := s.schedulesRepo.GetLastRun(ctx, scheduleKey)
	if err != nil && !errors.Is(err, repository.ErrJobScheduleNotFound) {
		return err
	}

	catchUpPeriod := opts.CatchUpPeriod
	if catchUpPeriod == 0 {
		catchUpPeriod = defaultCatchUpPeriod
	}

	middleware := cron.NewChain(
		cron.Recover(
			logger.SlogToCronLogger(s.log),
			cron.WithLogLevel(cron.LogLevelError),
		),
	)

	_, err = s.cron.AddJob(
		schedule,
		middleware.Then(cronJob),
		cron.WithName(scheduleKey),
		cron.WithPrev(lastRun),
		// Catch-up
		cron.WithMissedPolicy(cron.MissedRunOnce),
		cron.WithMissedGracePeriod(catchUpPeriod),
	)

	return err
}
