package logger

import (
	"log/slog"
	"os"
)

type Options struct {
	Level slog.Level
}

func (o Options) Equals(other Options) bool {
	return o.Level == other.Level
}

func New(opt Options) *slog.Logger {
	return slog.New(newBaseHandler(opt))
}

func NewDefault() *slog.Logger {
	return New(Options{
		Level: slog.LevelInfo,
	})
}

// ApplyOptions applies the options to the logger.
// It only works with a logger created by New.
func ApplyOptions(logger *slog.Logger, opt Options) {
	if h, ok := logger.Handler().(*dynamicHandler); ok {
		h.applyOptions(opt)
	}
}

func newBaseHandler(opt Options) slog.Handler {
	d := &dynamicHandler{
		level: &slog.LevelVar{},
	}

	d.Handler = slog.NewJSONHandler(
		os.Stdout,
		&slog.HandlerOptions{
			AddSource: true,
			Level:     d.level,
		},
	)

	d.applyOptions(opt)

	return d
}

type dynamicHandler struct {
	slog.Handler

	level *slog.LevelVar
}

func (h *dynamicHandler) applyOptions(opt Options) {
	h.level.Set(opt.Level)
}
