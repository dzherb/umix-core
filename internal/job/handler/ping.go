package handler

import (
	"context"
	"errors"
	"log/slog"

	"umix/internal/job/jobdef"
)

type PingHandler struct {
	log *slog.Logger
}

func NewPingHandler(log *slog.Logger) *PingHandler {
	return &PingHandler{
		log: log,
	}
}

func (p PingHandler) Handle(ctx context.Context, ping *jobdef.Ping) error {
	if ping.OK {
		p.log.InfoContext(ctx, "ping job is successful")

		return nil
	}

	return errors.New("ping job failed")
}
