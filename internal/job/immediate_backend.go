package job

import (
	"context"
	"fmt"
	"sync"
)

type ImmediateBackend struct {
	mu       sync.RWMutex
	handlers map[Key]func(context.Context, Message)
}

func NewImmediateBackend() *ImmediateBackend {
	return &ImmediateBackend{
		handlers: make(map[Key]func(context.Context, Message)),
	}
}

func (b *ImmediateBackend) RegisterHandler(
	_ context.Context,
	key Key,
	handler func(context.Context, Message),
) error {
	b.mu.Lock()

	if _, ok := b.handlers[key]; ok {
		return fmt.Errorf("handler already registered for job %s", key)
	}

	b.handlers[key] = handler

	b.mu.Unlock()

	return nil
}

func (b *ImmediateBackend) Dispatch(
	ctx context.Context,
	msg Message,
) error {
	b.mu.RLock()

	handler, ok := b.handlers[msg.Key]

	b.mu.RUnlock()

	if !ok {
		return fmt.Errorf("no handler registered for job %s", msg.Key)
	}

	handler(ctx, msg)

	return nil
}
