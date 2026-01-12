package logger

import (
	"context"

	"github.com/google/uuid"
)

type traceCtxKeyType string

const traceCtxKey traceCtxKeyType = "trace"

func NewTraceID() string {
	return uuid.New().String()
}

func ContextWithTraceID(
	ctx context.Context,
	traceID string,
) context.Context {
	return context.WithValue(ctx, traceCtxKey, traceID)
}

func TraceIDFromCtx(ctx context.Context) string {
	if v := ctx.Value(traceCtxKey); v != nil {
		return v.(string)
	}

	return ""
}
