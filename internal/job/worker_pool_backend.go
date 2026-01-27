package job

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
)

var (
	ErrRegisterAfterStart = errors.New(
		"cannot register handler after backend start",
	)
	ErrHandlerAlreadyRegistered = errors.New(
		"handler already registered for the job",
	)
	ErrBackendStopped = errors.New("job backend has been stopped")
)

type WorkerPoolBackend struct {
	log     *slog.Logger
	workers int

	queue chan Message

	mu       sync.RWMutex
	wg       sync.WaitGroup
	handlers map[Key]func(context.Context, Message)

	started atomic.Bool
	closed  atomic.Bool

	ctx    context.Context
	cancel context.CancelFunc
}

func NewWorkerPoolBackend(
	log *slog.Logger,
	workers int,
	queueSize int,
) *WorkerPoolBackend {
	if workers <= 0 {
		panic("workers must be greater than zero")
	}

	return &WorkerPoolBackend{
		workers:  workers,
		queue:    make(chan Message, queueSize),
		handlers: make(map[Key]func(context.Context, Message)),
		log:      log,
	}
}

func (b *WorkerPoolBackend) Start() {
	if b.started.Swap(true) {
		return
	}

	b.ctx, b.cancel = context.WithCancel(context.Background())

	for range b.workers {
		b.wg.Add(1)

		go b.workerLoop()
	}
}

func (b *WorkerPoolBackend) Stop(ctx context.Context) {
	if b.closed.Swap(true) {
		return
	}

	close(b.queue)

	done := make(chan struct{})

	go func() {
		b.wg.Wait()
		close(done)
	}()

	select {
	case <-done: // wait for executing handlers to finish
	case <-ctx.Done(): // but if ctx is done stop them immediately
		b.cancel()
	}
}

func (b *WorkerPoolBackend) RegisterHandler(
	_ context.Context,
	key Key,
	handler func(context.Context, Message),
) error {
	if b.started.Load() {
		return ErrRegisterAfterStart
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.handlers[key]; ok {
		return fmt.Errorf("%w: %s", ErrHandlerAlreadyRegistered, key)
	}

	b.handlers[key] = handler

	return nil
}

func (b *WorkerPoolBackend) Dispatch(
	ctx context.Context,
	msg Message,
) (err error) {
	if b.closed.Load() {
		return ErrBackendStopped
	}

	// in case of a race condition
	defer func() {
		if r := recover(); r != nil {
			err = ErrBackendStopped
		}
	}()

	select {
	case b.queue <- msg:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *WorkerPoolBackend) workerLoop() {
	defer b.wg.Done()

	for msg := range b.queue {
		// can omit mutex, handlers won't be modified after the pool start
		handler, ok := b.handlers[msg.Key]

		if !ok {
			b.log.Error(
				"no handler registered for job, skipping",
				slog.String("job", string(msg.Key)),
			)

			continue
		}

		handler(b.ctx, msg)
	}
}
