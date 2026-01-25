package postgres_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/tracelog"
	"github.com/stretchr/testify/require"

	"umix/internal/infra/postgres"
	"umix/internal/testkit"
)

func TestSlogTraceLogger_Levels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		pgxLevel tracelog.LogLevel
		want     slog.Level
	}{
		{"trace", tracelog.LogLevelTrace, slog.LevelDebug - 1},
		{"debug", tracelog.LogLevelDebug, slog.LevelDebug},
		{"info", tracelog.LogLevelInfo, slog.LevelInfo},
		{"warn", tracelog.LogLevelWarn, slog.LevelWarn},
		{"error", tracelog.LogLevelError, slog.LevelError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := testkit.NewSlogHandler()
			log := slog.New(h)
			l := postgres.NewSlogTraceLogger(log)

			l.Log(
				context.Background(),
				tt.pgxLevel,
				"msg",
				map[string]any{"a": 1},
			)

			require.Len(t, h.Records(), 1)

			rec := h.Records()[0]

			require.Equal(t, tt.want, rec.Level)
			require.Equal(t, "msg", rec.Message)

			attrs := map[string]any{}

			h.Records()[0].Attrs(func(a slog.Attr) bool {
				attrs[a.Key] = a.Value.Any()
				return true
			})

			require.EqualValues(t, 1, attrs["a"])
		})
	}
}

func TestSlogTraceLogger_NoneLevel(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)
	l := postgres.NewSlogTraceLogger(log)

	l.Log(
		context.Background(),
		tracelog.LogLevelNone,
		"msg",
		map[string]any{"a": 1},
	)

	require.Len(t, h.Records(), 0)
}

func TestSlogTraceLogger_TraceAddsPGXLevel(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)
	l := postgres.NewSlogTraceLogger(log)

	l.Log(
		context.Background(),
		tracelog.LogLevelTrace,
		"msg",
		nil,
	)

	require.Len(t, h.Records(), 1)

	found := false

	h.Records()[0].Attrs(func(a slog.Attr) bool {
		if a.Key == "pgx_log_level" {
			require.Equal(t, tracelog.LogLevelTrace, a.Value.Any())

			found = true
		}

		return true
	})

	require.True(t, found)
}

func TestSlogTraceLogger_InvalidLevel(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)
	l := postgres.NewSlogTraceLogger(log)

	l.Log(
		context.Background(),
		tracelog.LogLevel(999),
		"msg",
		nil,
	)

	require.Len(t, h.Records(), 1)
	rec := h.Records()[0]

	require.Equal(t, slog.LevelError, rec.Level)

	found := false

	rec.Attrs(func(a slog.Attr) bool {
		if a.Key == "invalid_pgx_log_level" {
			found = true
		}

		return true
	})

	require.True(t, found)
}
