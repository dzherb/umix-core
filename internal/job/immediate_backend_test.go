package job_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/job"
	"umix/internal/logger"
)

func TestImmediateBackend_PayloadPassed(t *testing.T) {
	t.Parallel()

	b := job.NewImmediateBackend()
	expected := []byte(`hello`)

	var called atomic.Bool

	err := b.RegisterHandler(
		context.Background(),
		"job.test",
		func(ctx context.Context, msg job.Message) {
			called.Store(true)

			assert.Equal(t, expected, msg.Payload)
		},
	)

	require.NoError(t, err)

	err = b.Dispatch(
		context.Background(),
		job.Message{
			Key:     "job.test",
			Payload: expected,
		},
	)

	require.NoError(t, err)
	assert.True(t, called.Load())
}

func TestImmediateBackend_ContextPassed(t *testing.T) {
	t.Parallel()

	b := job.NewImmediateBackend()
	traceID := logger.NewTraceID()
	ctx := logger.ContextWithTraceID(context.Background(), traceID)

	err := b.RegisterHandler(
		context.Background(),
		"job.test",
		func(ctx context.Context, msg job.Message) {
			require.Equal(t, traceID, logger.TraceIDFromCtx(ctx))
		},
	)

	require.NoError(t, err)

	err = b.Dispatch(
		ctx,
		job.Message{
			Key: "job.test",
		},
	)

	require.NoError(t, err)
}

func TestImmediateBackend_DuplicateHandler(t *testing.T) {
	t.Parallel()

	b := job.NewImmediateBackend()
	h := func(context.Context, job.Message) {}
	err := b.RegisterHandler(context.Background(), "job.test", h)

	require.NoError(t, err)

	err = b.RegisterHandler(context.Background(), "job.test", h)

	require.Error(t, err)
}

func TestImmediateBackend_NoHandler(t *testing.T) {
	t.Parallel()

	b := job.NewImmediateBackend()

	err := b.Dispatch(
		context.Background(),
		job.Message{
			Key: "job.unknown",
		},
	)

	require.Error(t, err)
}
