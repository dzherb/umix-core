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

func TestRegisterHandler_HandleCalled(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	handler := NewMockHandler[testJob](t)

	jobDef := testJob{Value: "hello"}

	handler.EXPECT().
		Handle(mock.Anything, jobDef).
		Return(nil)

	err := job.RegisterHandler[testJob](
		context.Background(),
		logger.Noop,
		backend,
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

func TestRegisterHandler_InvalidPayload(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)

	handler := NewMockHandler[testJob](t)

	err := job.RegisterHandler[testJob](
		context.Background(),
		log,
		backend,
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

func TestRegisterHandler_HandlerPanic(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)

	handler := NewMockHandler[testJob](t)

	jobDef := testJob{Value: "hello"}

	handler.EXPECT().Handle(mock.Anything, jobDef).Panic("boom")

	err := job.RegisterHandler[testJob](
		context.Background(),
		log,
		backend,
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

func TestRegisterHandler_HandlerError(t *testing.T) {
	t.Parallel()

	backend := newMockBackend()
	mockLogHandler := testkit.NewSlogHandler()
	log := slog.New(mockLogHandler)

	jobDef := testJob{Value: "hello"}
	handlerErr := errors.New("handler failed")

	handler := NewMockHandler[testJob](t)

	handler.EXPECT().
		Handle(mock.Anything, jobDef).
		Return(handlerErr)

	err := job.RegisterHandler[testJob](
		context.Background(),
		log,
		backend,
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
