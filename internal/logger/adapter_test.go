package logger_test

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"umix/internal/logger"
	"umix/internal/testkit"
)

func TestSlogToStdLog(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)

	std := logger.SlogToStdLog(log, slog.LevelWarn)
	std.Print("boom")

	require.Len(t, h.Records(), 1)
	require.Equal(t, slog.LevelWarn, h.Records()[0].Level)
	require.Equal(t, "boom", h.Records()[0].Message)
}

func TestSlogToCronLog(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)

	cronLog := logger.SlogToCronLogger(log)

	cronLog.Info("info log", "arg1", "val1")
	cronLog.Error(fmt.Errorf("boom"), "error log", "arg2", "val2")

	require.Len(t, h.Records(), 2)

	require.Equal(t, slog.LevelInfo, h.Records()[0].Level)
	require.Equal(t, "info log", h.Records()[0].Message)
	require.Condition(t, func() bool {
		hasArg := false

		h.Records()[0].Attrs(func(attr slog.Attr) bool {
			if attr.Key == "arg1" && attr.Value.String() == "val1" {
				hasArg = true
			}

			return true
		})

		return hasArg
	})

	require.Equal(t, slog.LevelError, h.Records()[1].Level)
	require.Equal(t, "error log", h.Records()[1].Message)
	require.Condition(t, func() bool {
		hasArg := false
		hasErrArg := false

		h.Records()[1].Attrs(func(attr slog.Attr) bool {
			if attr.Key == "arg2" && attr.Value.String() == "val2" {
				hasArg = true
			}

			if attr.Key == "error" && attr.Value.String() == "boom" {
				hasErrArg = true
			}

			return true
		})

		return hasArg && hasErrArg
	})
}
