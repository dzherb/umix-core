package job_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"umix/internal/job"
	"umix/internal/logger"
	"umix/internal/testkit"
)

type mockBackend struct {
	handlers map[job.Key]func(context.Context, job.Message)
	enqueued []job.Message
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

func (f *mockBackend) Enqueue(
	_ context.Context,
	msg job.Message,
) error {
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

func TestRegisterJobHandler_HandleCalled(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)
	handler := NewMockHandler[testJob](t)

	jobDef := testJob{Value: "hello"}

	handler.EXPECT().
		Handle(mock.Anything, jobDef).
		Return(nil)

	err := job.RegisterJobHandler[testJob](
		context.Background(),
		dispatcher,
		handler,
	)
	require.NoError(t, err)

	payload, _ := json.Marshal(jobDef)

	msg := job.Message{
		Key:     testJobKey,
		Payload: payload,
		TraceID: logger.NewTraceID(),
	}

	require.Contains(t, backend.handlers, testJobKey)

	backend.handlers[testJobKey](context.Background(), msg)
}

func TestRegisterJobHandler_InvalidPayload(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)
	dispatcher := job.NewDispatcher(log, backend)

	handler := NewMockHandler[testJob](t)

	err := job.RegisterJobHandler[testJob](
		context.Background(),
		dispatcher,
		handler,
	)
	require.NoError(t, err)

	msg := job.Message{
		Key:     testJobKey,
		Payload: []byte(`{invalid json`),
		TraceID: logger.NewTraceID(),
	}

	require.NotPanics(t, func() {
		backend.handlers["test.job"](context.Background(), msg)
	})

	require.Equal(t, 1, len(mockLogHandler.Records()))
	require.Equal(t, slog.LevelError, mockLogHandler.Records()[0].Level)
	require.Contains(
		t,
		mockLogHandler.Records()[0].Message,
		"unmarshalling job",
	)
}

func TestRegisterJobHandler_HandlerPanic(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)
	dispatcher := job.NewDispatcher(log, backend)

	handler := NewMockHandler[testJob](t)

	jobDef := testJob{Value: "hello"}

	handler.EXPECT().Handle(mock.Anything, jobDef).Panic("boom")

	err := job.RegisterJobHandler[testJob](
		context.Background(),
		dispatcher,
		handler,
	)
	require.NoError(t, err)

	payload, _ := json.Marshal(jobDef)

	msg := job.Message{
		Key:     testJobKey,
		Payload: payload,
		TraceID: logger.NewTraceID(),
	}

	require.NotPanics(t, func() {
		backend.handlers["test.job"](context.Background(), msg)
	})

	require.Equal(t, 1, len(mockLogHandler.Records()))
	require.Equal(t, slog.LevelError, mockLogHandler.Records()[0].Level)

	panicLogged := false

	mockLogHandler.Records()[0].Attrs(func(attr slog.Attr) bool {
		if attr.Key == "panic" {
			require.Equal(
				t, "boom",
				attr.Value.String(),
			)

			panicLogged = true

			return false
		}

		return true
	})

	require.True(t, panicLogged)
}

func TestRegisterJobHandler_HandlerError(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)
	dispatcher := job.NewDispatcher(log, backend)

	jobDef := testJob{Value: "hello"}
	handlerErr := errors.New("handler failed")

	handler := NewMockHandler[testJob](t)

	handler.EXPECT().
		Handle(mock.Anything, jobDef).
		Return(handlerErr)

	err := job.RegisterJobHandler[testJob](
		context.Background(),
		dispatcher,
		handler,
	)
	require.NoError(t, err)

	payload, _ := json.Marshal(jobDef)

	msg := job.Message{
		Key:     testJobKey,
		Payload: payload,
		TraceID: logger.NewTraceID(),
	}

	backend.handlers["test.job"](context.Background(), msg)

	require.Equal(t, 1, len(mockLogHandler.Records()))
	require.Equal(t, slog.LevelError, mockLogHandler.Records()[0].Level)

	errLogged := false

	mockLogHandler.Records()[0].Attrs(func(attr slog.Attr) bool {
		if attr.Key == "error" {
			require.Equal(
				t, handlerErr.Error(),
				attr.Value.String(),
			)

			errLogged = true

			return false
		}

		return true
	})

	require.True(t, errLogged)
}

func TestDispatcher_Enqueue(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	traceID := logger.NewTraceID()
	ctx := logger.ContextWithTraceID(
		context.Background(),
		traceID,
	)

	j := testJob{Value: "world"}

	err := dispatcher.Enqueue(
		ctx,
		j,
		job.EnqueueOptions{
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

func TestDispatcher_EnqueueWithNoTraceIDCtx(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	j := testJob{Value: "world"}

	err := dispatcher.Enqueue(
		context.Background(),
		j,
		job.EnqueueOptions{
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

func TestDispatcher_EnqueueMarshalError(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	dispatcher := job.NewDispatcher(logger.Noop, backend)

	traceID := logger.NewTraceID()
	ctx := logger.ContextWithTraceID(
		context.Background(),
		traceID,
	)

	j := &unserializableJob{Value: make(chan struct{})}

	err := dispatcher.Enqueue(
		ctx,
		j,
		job.EnqueueOptions{
			Priority: 5,
		},
	)

	require.ErrorContains(t, err, "marshal")
	require.Len(t, backend.enqueued, 0)
}
