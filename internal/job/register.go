package job

import (
	"context"
	"encoding/json"
	"log/slog"

	"umix/internal/logger"
)

// Handler represents a typed job handler.
type Handler[T Job] interface {
	Handle(ctx context.Context, payload T) error
}

// RegisterHandler registers a typed job handler for a specific job kind.
// The handler execution is protected from panics and enriched with
// trace ID context derived from the job message.
//
// It should only be called if the current process is meant to execute jobs.
func RegisterHandler[T Job](
	ctx context.Context,
	log *slog.Logger,
	backend Backend,
	handler Handler[T],
) error {
	jobKey := (*new(T)).Key()

	backendHandler := func(ctx context.Context, msg Message) {
		var payload T

		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			log.ErrorContext(
				ctx,
				"error unmarshalling job payload",
				logger.ErrorAttr(err),
				slog.String("job", string(jobKey)),
			)

			return
		}

		err := handler.Handle(
			ctx,
			payload,
		)
		if err != nil {
			log.ErrorContext(
				ctx,
				"error handling a job",
				logger.ErrorAttr(err),
				slog.String("job", string(jobKey)),
			)
		}
	}

	return backend.RegisterHandler(
		ctx,
		jobKey,
		// Middlewares probably should be pluggable,
		// but for now this is fine.
		TraceIDCtxMiddleware()(
			PanicRecoverMiddleware(log)(
				backendHandler,
			),
		),
	)
}
