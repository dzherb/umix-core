package job

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/google/uuid"

	"umix/internal/logger"
)

type Message struct {
	Key      Key
	Payload  []byte
	TraceID  uuid.UUID
	Priority int
}

// Backend defines a pluggable backend for job dispatching and handling.
type Backend interface {
	Dispatch(
		ctx context.Context,
		msg Message,
	) error

	RegisterHandler(
		ctx context.Context,
		key Key,
		handler func(context.Context, Message),
	) error
}

type backendHandler = func(context.Context, Message)

func TraceIDCtxMiddleware() func(handler backendHandler) backendHandler {
	return func(handler backendHandler) backendHandler {
		return func(ctx context.Context, msg Message) {
			ctxWithTraceID := logger.ContextWithTraceID(
				ctx,
				msg.TraceID,
			)

			handler(ctxWithTraceID, msg)
		}
	}
}

func PanicRecoverMiddleware(
	log *slog.Logger,
) func(handler backendHandler) backendHandler {
	return func(handler backendHandler) backendHandler {
		return func(ctx context.Context, msg Message) {
			defer func() {
				if r := recover(); r != nil {
					log.ErrorContext(
						ctx,
						"panic while handling a job",
						slog.String("panic", fmt.Sprintf("%v", r)),
						slog.String("stack", string(debug.Stack())),
						slog.String("job", string(msg.Key)),
					)
				}
			}()

			handler(ctx, msg)
		}
	}
}
