package scheduler_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/netresearch/go-cron"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"umix/internal/job"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/scheduler"
	"umix/internal/testkit"
)

type testJob struct {
}

func (j *testJob) Key() job.Key {
	return "test.job"
}

const validSchedule = "*/2 * * * *"

var testJobValidScheduleKey = fmt.Sprintf("test.job:%s", validSchedule)

func TestCronScheduler_JobIsDispatched(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}
	dispatchOpts := job.DispatchOptions{
		Priority: 2,
	}

	dispatcher.EXPECT().
		Dispatch(
			mock.MatchedBy(func(ctx context.Context) bool {
				return logger.TraceIDFromCtx(ctx) != uuid.Nil
			}),
			testJ,
			dispatchOpts,
		).
		Return(nil).
		Once()

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
		).
		Return(
			time.Now().Add(-10*time.Minute),
			nil,
		).
		Once()

	schedulesRepo.EXPECT().
		SetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
			mock.MatchedBy(func(lastRun time.Time) bool {
				return lastRun.After(time.Now().Add(-1 * time.Second))
			}),
			scheduler.DefaultCatchUpPeriod,
		).
		Return(nil).
		Once()

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		testJ,
		scheduler.CronScheduleOptions{
			DispatchOptions: dispatchOpts,
		},
	)

	require.NoError(t, err)
	require.Len(t, cronEngine.Entries(), 1)

	cronEngine.Entries()[0].Run()
}

func TestCronScheduler_NoSchedulingAfterStart(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cron.New(),
		dispatcher,
		schedulesRepo,
	)

	sched.Start()

	t.Cleanup(func() {
		sched.Stop(context.Background())
	})

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		&testJob{},
		scheduler.CronScheduleOptions{},
	)

	assert.ErrorIs(t, err, scheduler.ErrSchedulerRunning)
}

// Just a simple enough test case to make sure the cron.Cron
// catch-up mechanism is properly activated by our CronScheduler.
func TestCronScheduler_CatchUp(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	schedule := "30 * * * *"
	scheduleKey := fmt.Sprintf("%s:%s", testJ.Key(), schedule)

	dispatched := false

	dispatcher.EXPECT().
		Dispatch(
			mock.Anything,
			testJ,
			mock.Anything,
		).
		RunAndReturn(
			func(_ context.Context, _ job.Job, _ job.DispatchOptions) error {
				dispatched = true
				return nil
			},
		).
		Once()

	fakeNow := time.Date(
		2026, 1, 10, 12,
		32, // 2 minutes after the supposed cron trigger
		0, 0, time.Local,
	)

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			scheduleKey,
		).
		Return(
			// last run was a few minutes before the supposed trigger
			fakeNow.Add(-5*time.Minute),
			nil,
		).
		Once()

	schedulesRepo.EXPECT().
		SetLastRun(
			mock.Anything,
			scheduleKey,
			mock.Anything,
			mock.Anything,
		).
		Return(nil).
		Once()

	fakeClock := cron.NewFakeClock(fakeNow)
	cronEngine := cron.New(cron.WithClock(fakeClock))

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		schedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	require.NoError(t, err)

	sched.Start()

	t.Cleanup(func() {
		sched.Stop(context.Background())
	})

	assert.Eventually(t, func() bool {
		return dispatched
	},
		1*time.Second,
		10*time.Millisecond,
		"should catch-up on a missed trigger",
	)
}

func TestCronScheduler_LastRunNotFound(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	dispatcher.EXPECT().
		Dispatch(
			mock.MatchedBy(func(ctx context.Context) bool {
				return logger.TraceIDFromCtx(ctx) != uuid.Nil
			}),
			testJ,
			mock.Anything,
		).
		Return(nil).
		Once()

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
		).
		Return(
			time.Time{},
			repository.ErrJobScheduleNotFound,
		).
		Once()

	schedulesRepo.EXPECT().
		SetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
			mock.MatchedBy(func(lastRun time.Time) bool {
				return lastRun.After(time.Now().Add(-1 * time.Second))
			}),
			scheduler.DefaultCatchUpPeriod,
		).
		Return(nil).
		Once()

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	require.NoError(t, err)
	require.Len(t, cronEngine.Entries(), 1)

	cronEngine.Entries()[0].Run()
}

func TestCronScheduler_InvalidSchedule(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	schedule := "*/2 fefe * * * *"
	scheduleKey := fmt.Sprintf("%s:%s", testJ.Key(), schedule)

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			scheduleKey,
		).
		Return(
			time.Now().Add(-10*time.Minute),
			nil,
		).
		Once()

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		schedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	assert.ErrorContains(t, err, "fefe")
	assert.Len(t, cronEngine.Entries(), 0)
}

func TestCronScheduler_DispatchPanic(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	dispatcher.EXPECT().
		Dispatch(
			mock.Anything,
			testJ,
			mock.Anything,
		).
		Panic("boom")

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
		).
		Return(
			time.Now().Add(-10*time.Minute),
			nil,
		).
		Once()

	schedulesRepo.EXPECT().
		SetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
			mock.Anything,
			scheduler.DefaultCatchUpPeriod,
		).
		Return(nil).
		Once()

	logHandler := testkit.NewSlogHandler()
	log := slog.New(logHandler)

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		log,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	require.NoError(t, err)
	require.Len(t, cronEngine.Entries(), 1)

	require.NotPanics(t, func() {
		cronEngine.Entries()[0].Run()
	})

	require.GreaterOrEqual(t, len(logHandler.Records()), 1)
	require.Condition(t, func() bool {
		for _, record := range logHandler.Records() {
			if record.Level == slog.LevelError &&
				strings.Contains(record.Message, "panic") {
				return true
			}
		}

		return false
	}, "should capture panic log")
}

func TestCronScheduler_GetLastRunError(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
		).
		Return(
			time.Time{},
			fmt.Errorf("oops"),
		).
		Once()

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		logger.Noop,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	require.ErrorContains(t, err, "oops")
	require.Len(t, cronEngine.Entries(), 0)
}

func TestCronScheduler_SetLastRunError(t *testing.T) {
	t.Parallel()

	dispatcher := newMockJobDispatcher(t)
	schedulesRepo := newMockJobSchedulesRepository(t)

	testJ := &testJob{}

	dispatcher.EXPECT().
		Dispatch(
			mock.Anything,
			testJ,
			mock.Anything,
		).
		Return(nil).
		Once()

	schedulesRepo.EXPECT().
		GetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
		).
		Return(
			time.Now().Add(-10*time.Minute),
			nil,
		).
		Once()

	schedulesRepo.EXPECT().
		SetLastRun(
			mock.Anything,
			testJobValidScheduleKey,
			mock.Anything,
			mock.Anything,
		).
		// this error should not stop the dispatcher from dispatching
		Return(fmt.Errorf("oops")).
		Once()

	logHandler := testkit.NewSlogHandler()
	log := slog.New(logHandler)

	cronEngine := cron.New()

	sched := scheduler.NewCronScheduler(
		log,
		cronEngine,
		dispatcher,
		schedulesRepo,
	)

	err := sched.Schedule(
		context.Background(),
		validSchedule,
		testJ,
		scheduler.CronScheduleOptions{},
	)

	require.NoError(t, err)
	require.Len(t, cronEngine.Entries(), 1)

	cronEngine.Entries()[0].Run()

	require.GreaterOrEqual(t, len(logHandler.Records()), 1)
	require.Condition(t, func() bool {
		for _, record := range logHandler.Records() {
			if record.Level == slog.LevelError {
				errFound := false

				record.Attrs(func(attr slog.Attr) bool {
					if attr.Key == "error" {
						errFound = attr.Value.String() == "oops"
						return true
					}

					return errFound
				})

				return true
			}
		}

		return false
	}, "should log SetLastRun error")
}
