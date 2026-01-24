package logger

import (
	"context"
	"log/slog"
)

const TraceIDLogKey = "trace_id"

type loggerCtxKey struct{}

func ContextWithLogger(
	ctx context.Context,
	log *slog.Logger,
) context.Context {
	if log == nil {
		return ctx
	}

	return context.WithValue(ctx, loggerCtxKey{}, log)
}

// FromContext retrieves a logger from the context,
// if there's none it returns a fallback one.
func FromContext(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if v := ctx.Value(loggerCtxKey{}); v != nil {
		return v.(*slog.Logger)
	}

	return fallback
}
