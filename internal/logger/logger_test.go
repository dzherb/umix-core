package logger_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"umix/internal/logger"
	"umix/internal/testkit"
)

func TestLoggerCtx(t *testing.T) {
	t.Parallel()

	ctxNoLog := context.Background()

	h1 := testkit.NewSlogHandler()
	log := slog.New(h1)

	ctxLog := logger.ContextWithLogger(ctxNoLog, log)

	wrappedCtx := context.WithValue(
		ctxLog,
		"test_key", //nolint:staticcheck
		"some_val",
	)

	logger.FromContext(wrappedCtx, logger.Noop).Info("info from log")

	assert.Equal(t, 1, len(h1.Records()))
	assert.Equal(t, "info from log", h1.Records()[0].Message)

	h2 := testkit.NewSlogHandler()
	fallbackLog := slog.New(h2)

	logger.FromContext(ctxNoLog, fallbackLog).Info("info from fallbackLog")

	assert.Equal(t, 1, len(h2.Records()))
	assert.Equal(t, "info from fallbackLog", h2.Records()[0].Message)
}

func TestNilLoggerCtx(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	ctx = logger.ContextWithLogger(ctx, nil)

	assert.NotPanics(t, func() {
		logger.FromContext(ctx, logger.Noop).Info("should not panic")
	})
}

func TestNoop(t *testing.T) {
	t.Parallel()

	assert.NotPanics(t, func() {
		logger.Noop.Info("should not panic")
		logger.Noop.With("arg1", "val1").Info("should not panic")
		logger.Noop.WithGroup("group").Info("should not panic")
	})

	assert.False(t, logger.Noop.Enabled(context.Background(), slog.LevelError))
}

func TestTrace(t *testing.T) {
	t.Parallel()

	traceID := logger.NewTraceID()

	ctxWithTrace := logger.ContextWithTraceID(context.Background(), traceID)

	wrappedCtx := context.WithValue(
		ctxWithTrace,
		"test_key", //nolint:staticcheck
		"some_val",
	)

	assert.Equal(t, traceID, logger.TraceIDFromCtx(wrappedCtx))

	assert.Equal(t, uuid.Nil, logger.TraceIDFromCtx(context.Background()))
}
