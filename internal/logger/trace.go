package logger

import (
	"context"

	"github.com/google/uuid"
)

type traceCtxKeyType string

const traceCtxKey traceCtxKeyType = "trace"

func NewTraceID() uuid.UUID {
	id, _ := uuid.NewV7()
	return id
}

func ContextWithTraceID(
	ctx context.Context,
	traceID uuid.UUID,
) context.Context {
	if traceID == uuid.Nil {
		return ctx
	}

	return context.WithValue(ctx, traceCtxKey, traceID)
}

func TraceIDFromCtx(ctx context.Context) uuid.UUID {
	if v := ctx.Value(traceCtxKey); v != nil {
		return v.(uuid.UUID)
	}

	return uuid.Nil
}
