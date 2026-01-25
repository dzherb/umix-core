package job

import (
	"context"
	"errors"
	"log/slog"
)

type PingJob struct {
	OK bool `json:"ok"`
}

func NewPingJob() *PingJob {
	return &PingJob{
		OK: true,
	}
}

const pingJobKey Key = "health.ping"

func (p *PingJob) Key() Key {
	return pingJobKey
}

type PingJobHandler struct {
	log *slog.Logger
}

func NewPingJobHandler(log *slog.Logger) *PingJobHandler {
	return &PingJobHandler{
		log: log,
	}
}

func (p PingJobHandler) Handle(ctx context.Context, ping *PingJob) error {
	if ping.OK {
		p.log.DebugContext(ctx, "ping job is successful")

		return nil
	}

	return errors.New("ping job failed")
}
