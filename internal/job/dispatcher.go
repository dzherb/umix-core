package job

import (
	"context"
	"encoding/json"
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

// Backend defines a pluggable backend for job dispatching.
type Backend interface {
	RegisterHandler(
		ctx context.Context,
		key Key,
		handler func(context.Context, Message),
	) error

	Enqueue(
		ctx context.Context,
		msg Message,
	) error
}

type EnqueueOptions struct {
	Priority int
}

// Dispatcher is a facade responsible for job serialization and routing.
type Dispatcher struct {
	log     *slog.Logger
	backend Backend
}

func NewDispatcher(
	log *slog.Logger,
	backend Backend,
) *Dispatcher {
	return &Dispatcher{
		log:     log,
		backend: backend,
	}
}

// RegisterJobHandler registers a typed job handler for a specific job kind.
// The handler execution is protected from panics and enriched with
// trace ID context derived from the job message.
//
// Note: This function is defined outside of Dispatcher due to current
// Go generics limitations (methods cannot have independent type parameters).
func RegisterJobHandler[T Job](
	ctx context.Context,
	dispatcher *Dispatcher,
	handler Handler[T],
) error {
	jobKey := (*new(T)).Key()

	return dispatcher.backend.RegisterHandler(
		ctx,
		jobKey,
		func(ctx context.Context, msg Message) {
			log := dispatcher.log.With(
				slog.String(
					"job", string(jobKey),
				),
			)

			ctxWithTraceID := logger.ContextWithTraceID(
				ctx,
				msg.TraceID,
			)

			defer func() {
				if r := recover(); r != nil {
					log.ErrorContext(
						ctxWithTraceID,
						"panic while handling a job",
						slog.String("panic", fmt.Sprintf("%v", r)),
						slog.String("stack", string(debug.Stack())),
					)
				}
			}()

			var payload T

			if err := json.Unmarshal(msg.Payload, &payload); err != nil {
				log.ErrorContext(
					ctxWithTraceID,
					"error unmarshalling job payload",
					slog.String("error", err.Error()),
				)

				return
			}

			err := handler.Handle(
				ctxWithTraceID,
				payload,
			)
			if err != nil {
				log.ErrorContext(
					ctxWithTraceID,
					"error handling a job",
					slog.String("error", err.Error()),
				)
			}
		},
	)
}

func (m *Dispatcher) Enqueue(
	ctx context.Context,
	job Job,
	opts EnqueueOptions,
) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal job %s: %w", job.Key(), err)
	}

	traceID := logger.TraceIDFromCtx(ctx)
	if traceID == uuid.Nil {
		traceID = logger.NewTraceID()

		m.log.DebugContext(
			ctx,
			"trace id not found while enqueueing a job, generated a new one",
			slog.String("job", string(job.Key())),
			slog.String(logger.TraceIDLogKey, traceID.String()),
		)
	}

	return m.backend.Enqueue(
		ctx,
		Message{
			Key:      job.Key(),
			Payload:  payload,
			TraceID:  traceID,
			Priority: opts.Priority,
		},
	)
}
