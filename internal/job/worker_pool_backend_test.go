package job_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"umix/internal/job"
	"umix/internal/logger"
)

func TestWorkerPoolBackend_EnqueueAndHandle(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)

	var called atomic.Bool

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(ctx context.Context, msg job.Message) {
			called.Store(true)
		},
	)

	require.NoError(t, err)

	b.Start()
	defer b.Stop(context.Background())

	err = b.Dispatch(
		context.Background(),
		job.Message{
			Key: "job",
		},
	)

	require.NoError(t, err)

	require.Eventually(
		t, called.Load,
		time.Second,
		10*time.Millisecond,
	)
}

func TestWorkerPoolBackend_MultipleWorkers(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 4, 10)

	var running atomic.Int32

	mu := sync.Mutex{}

	maxConcurrent := int32(0)

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(ctx context.Context, msg job.Message) {
			n := running.Add(1)

			mu.Lock()

			if n > maxConcurrent {
				maxConcurrent = n
			}

			mu.Unlock()

			time.Sleep(20 * time.Millisecond)

			running.Add(-1)
		},
	)

	require.NoError(t, err)

	b.Start()
	defer b.Stop(context.Background())

	for range 8 {
		require.NoError(t, b.Dispatch(
			context.Background(),
			job.Message{
				Key: "job",
			},
		))
	}

	require.Eventually(t, func() bool {
		return maxConcurrent > 1
	},
		time.Second,
		10*time.Millisecond,
	)
}

func TestWorkerPoolBackend_RegisterAfterStart(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)

	b.Start()
	defer b.Stop(context.Background())

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(context.Context, job.Message) {},
	)

	require.ErrorIs(t, err, job.ErrRegisterAfterStart)
}

func TestWorkerPoolBackend_DuplicateRegister(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(context.Context, job.Message) {},
	)

	require.Nil(t, err)

	err = b.RegisterHandler(
		context.Background(),
		"job",
		func(context.Context, job.Message) {},
	)

	require.ErrorIs(t, err, job.ErrHandlerAlreadyRegistered)
}

func TestWorkerPoolBackend_EnqueueAfterStop(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)
	b.Start()

	b.Stop(context.Background())

	err := b.Dispatch(context.Background(), job.Message{
		Key: "job",
	})

	require.ErrorIs(t, err, job.ErrBackendStopped)
}

func TestWorkerPoolBackend_GracefulStop(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)

	done := make(chan struct{})

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(ctx context.Context, msg job.Message) {
			time.Sleep(50 * time.Millisecond)
			close(done)
		},
	)

	require.NoError(t, err)

	b.Start()

	err = b.Dispatch(context.Background(), job.Message{
		Key: "job",
	})

	require.NoError(t, err)

	stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	b.Stop(stopCtx)

	select {
	case <-done:
		// ok
	default:
		require.FailNow(t, "handler did not finish before graceful stop")
	}
}

func TestWorkerPoolBackend_ForcedStopCancelsContext(t *testing.T) {
	t.Parallel()

	b := job.NewWorkerPoolBackend(logger.Noop, 1, 1)

	canceled := make(chan struct{})

	err := b.RegisterHandler(
		context.Background(),
		"job",
		func(ctx context.Context, msg job.Message) {
			<-ctx.Done()
			close(canceled)
		},
	)

	require.NoError(t, err)

	b.Start()

	err = b.Dispatch(
		context.Background(),
		job.Message{
			Key: "job",
		},
	)

	require.NoError(t, err)

	stopCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Millisecond,
	)
	defer cancel()

	b.Stop(stopCtx)

	require.Eventually(t, func() bool {
		select {
		case <-canceled:
			return true
		default:
			return false
		}
	},
		time.Second,
		10*time.Millisecond,
	)
}
