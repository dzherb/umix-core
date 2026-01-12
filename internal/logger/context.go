package logger

import (
	"context"
	"log/slog"
)

type loggerCtxKey struct{}

func FromContext(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if v := ctx.Value(loggerCtxKey{}); v != nil {
		return v.(*slog.Logger)
	}

	return fallback
}

func ContextWithLogger(
	ctx context.Context,
	logger *slog.Logger,
) context.Context {
	return context.WithValue(ctx, loggerCtxKey{}, logger)
}
