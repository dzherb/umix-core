package logger

import (
	"context"
	"log"
	"log/slog"
	"strings"

	"github.com/netresearch/go-cron"
)

func SlogToStdLog(
	logger *slog.Logger,
	level slog.Level,
) *log.Logger {
	return log.New(
		&slogWriter{
			logger: logger,
			level:  level,
		},
		"",
		0,
	)
}

type slogWriter struct {
	logger *slog.Logger
	level  slog.Level
}

func (w *slogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\n")

	w.logger.Log(context.Background(), w.level, msg) //nolint:sloglint

	return len(p), nil
}

func SlogToCronLogger(
	logger *slog.Logger,
) cron.Logger {
	return &cronLogger{logger: logger}
}

type cronLogger struct {
	logger *slog.Logger
}

func (c *cronLogger) Info(msg string, keysAndValues ...any) {
	c.logger.Info(
		msg, //nolint:sloglint
		keysAndValues...,
	)
}

func (c *cronLogger) Error(err error, msg string, keysAndValues ...any) {
	keysAndValues = append(keysAndValues, ErrorAttr(err))

	c.logger.Error(
		msg, //nolint:sloglint
		keysAndValues...,
	)
}
