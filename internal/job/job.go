package job

import "context"

type Key string

// Job represents a dispatchable asynchronous task.
// It must be JSON-serializable and provide a stable Key on a zero value.
type Job interface {
	Key() Key
}

type Handler[T Job] interface {
	Handle(ctx context.Context, payload T) error
}

type HandlerFunc[T Job] func(context.Context, T) error

func (h HandlerFunc[T]) Handle(ctx context.Context, payload T) error {
	return h(ctx, payload)
}
