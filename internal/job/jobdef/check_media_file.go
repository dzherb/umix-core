package jobdef

import (
	"github.com/google/uuid"

	"umix/internal/job"
)

type CheckMediaFile struct {
	MediaID uuid.UUID `json:"media_id"`
}

func (c *CheckMediaFile) Key() job.Key {
	return "media.check"
}
