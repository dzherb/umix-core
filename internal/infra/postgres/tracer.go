package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/tracelog"

	"umix/internal/logger"
)

func NewQueryTracer(
	log *slog.Logger,
	level tracelog.LogLevel,
) pgx.QueryTracer {
	return &tracelog.TraceLog{
		Logger:   newSlogTraceLogger(log),
		LogLevel: level,
	}
}

type slogTraceLogger struct {
	l *slog.Logger
}

var _ tracelog.Logger = new(slogTraceLogger)

func newSlogTraceLogger(l *slog.Logger) *slogTraceLogger {
	return &slogTraceLogger{
		l: l,
	}
}

func (l *slogTraceLogger) Log(
	ctx context.Context,
	level tracelog.LogLevel,
	msg string,
	data map[string]any,
) {
	attrs := make([]slog.Attr, 0, len(data))
	for k, v := range data {
		attrs = append(attrs, slog.Any(k, v))
	}

	var lvl slog.Level

	switch level {
	case tracelog.LogLevelTrace:
		lvl = slog.LevelDebug - 1

		attrs = append(attrs, slog.Any("pgx_log_level", level))
	case tracelog.LogLevelDebug:
		lvl = slog.LevelDebug
	case tracelog.LogLevelInfo:
		lvl = slog.LevelInfo
	case tracelog.LogLevelWarn:
		lvl = slog.LevelWarn
	case tracelog.LogLevelError:
		lvl = slog.LevelError
	case tracelog.LogLevelNone:
		return
	default:
		lvl = slog.LevelError

		attrs = append(
			attrs,
			slog.Any(
				"invalid_pgx_log_level",
				fmt.Errorf("invalid pgx log level: %v", level),
			),
		)
	}

	logger.FromContext(ctx, l.l).
		LogAttrs(ctx, lvl, msg, attrs...) //nolint:sloglint
}
