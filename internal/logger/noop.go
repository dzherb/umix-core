package logger

import (
	"context"
	"log/slog"
)

var Noop = slog.New(noopHandler{})

type noopHandler struct{}

var _ slog.Handler = new(noopHandler)

func (n noopHandler) Enabled(context.Context, slog.Level) bool {
	return false
}

func (n noopHandler) Handle(context.Context, slog.Record) error {
	return nil
}

func (n noopHandler) WithAttrs([]slog.Attr) slog.Handler {
	return n
}

func (n noopHandler) WithGroup(string) slog.Handler {
	return n
}
