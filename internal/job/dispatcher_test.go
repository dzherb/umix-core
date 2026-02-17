package job_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"umix/internal/job"
	"umix/internal/logger"
)

type mockBackend struct {
	handlers map[job.Key]func(context.Context, job.Message)
	enqueued []job.Message
	timeout  time.Duration
}

func newMockBackend() *mockBackend {
	return &mockBackend{
		handlers: make(
			map[job.Key]func(context.Context, job.Message),
		),
	}
}

func (f *mockBackend) RegisterHandler(
	_ context.Context,
	key job.Key,
	handler func(context.Context, job.Message),
) error {
	f.handlers[key] = handler
	return nil
}

func (f *mockBackend) Dispatch(
	ctx context.Context,
	msg job.Message,
) error {
	if f.timeout > 0 {
		select {
		case <-time.After(f.timeout):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	f.enqueued = append(f.enqueued, msg)

	return nil
}

const testJobKey job.Key = "test.job"

type testJob struct {
	Value string `json:"value"`
}

func (testJob) Key() job.Key {
	return testJobKey
}

func TestDispatcher_Dispatch(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	traceID := logger.NewTraceID()
	ctx := logger.ContextWithTraceID(
		context.Background(),
		traceID,
	)

	j := testJob{Value: "world"}

	err := dispatcher.Dispatch(
		ctx, j,
		job.DispatchOptions{
			Priority: 5,
		},
	)

	require.NoError(t, err)
	require.Len(t, backend.enqueued, 1)

	msg := backend.enqueued[0]

	require.Equal(t, traceID, msg.TraceID)
	require.Equal(t, 5, msg.Priority)

	var decoded testJob

	err = json.Unmarshal(msg.Payload, &decoded)

	require.NoError(t, err)
	require.Equal(t, "world", decoded.Value)
}

func TestDispatcher_DispatchWithNoTraceIDCtx(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	j := testJob{Value: "world"}

	err := dispatcher.Dispatch(
		context.Background(), j,
		job.DispatchOptions{
			Priority: 5,
		},
	)

	require.NoError(t, err)
	require.Len(t, backend.enqueued, 1)

	msg := backend.enqueued[0]

	require.NotEmpty(t, msg.TraceID)
}

type unserializableJob struct {
	Value chan struct{} `json:"value"`
}

func (u *unserializableJob) Key() job.Key {
	return "test.job"
}

func TestDispatcher_DispatchMarshalError(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	traceID := logger.NewTraceID()
	ctx := logger.ContextWithTraceID(
		context.Background(),
		traceID,
	)

	j := &unserializableJob{Value: make(chan struct{})}

	err := dispatcher.Dispatch(
		ctx, j,
		job.DispatchOptions{
			Priority: 5,
		},
	)

	require.ErrorContains(t, err, "marshal")
	require.Len(t, backend.enqueued, 0)
}

func TestDispatcher_DispatchTimeout(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	backend.timeout = 100 * time.Millisecond
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	job.SetTimeout(dispatcher, time.Millisecond*10)

	ctx := logger.ContextWithTraceID(
		context.Background(),
		logger.NewTraceID(),
	)

	j := testJob{Value: "world"}

	err := dispatcher.Dispatch(
		ctx, j,
		job.DispatchOptions{
			Priority: 5,
		},
	)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Len(t, backend.enqueued, 0)
}
