package job

import (
	"context"
	"errors"

	"umix/internal/logger"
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

var PingJobHandler = HandlerFunc[*PingJob](
	func(ctx context.Context, ping *PingJob) error {
		if ping.OK {
			logger.FromContext(ctx, logger.Noop).
				Debug("ping job is successful")

			return nil
		}

		return errors.New("ping job failed")
	},
)
