package app

import (
	"fmt"
	"sync/atomic"
)

type Provider[T any] struct {
	v atomic.Pointer[T]
}

func (p *Provider[T]) Set(v T) {
	p.v.Store(&v)
}

func (p *Provider[T]) IsSet() bool {
	return p.v.Load() != nil
}

func (p *Provider[T]) Get() T {
	ptr := p.v.Load()
	if ptr == nil {
		panic(fmt.Sprintf("%T provider accessed before Start/Reload", new(T)))
	}

	return *ptr
}

func (p *Provider[T]) Swap(v T) T {
	old := p.v.Swap(&v)
	if old == nil {
		var old T
		return old
	}

	return *old
}
