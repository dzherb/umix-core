package job

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"umix/internal/logger"
)

// Dispatcher is a facade responsible for job serialization and routing.
type Dispatcher struct {
	log     *slog.Logger
	backend Backend
	timeout time.Duration
}

func NewDispatcher(
	log *slog.Logger,
	backend Backend,
) *Dispatcher {
	return &Dispatcher{
		log:     log,
		backend: backend,
		timeout: dispatchHardTimeout,
	}
}

type DispatchOptions struct {
	Priority int
}

const dispatchHardTimeout = time.Second * 5

func (m *Dispatcher) Dispatch(
	ctx context.Context,
	job Job,
	opts DispatchOptions,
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

	timeoutCtx, cancel := context.WithTimeout(ctx, m.timeout)

	defer cancel()

	return m.backend.Dispatch(
		timeoutCtx,
		Message{
			Key:      job.Key(),
			Payload:  payload,
			TraceID:  traceID,
			Priority: opts.Priority,
		},
	)
}
