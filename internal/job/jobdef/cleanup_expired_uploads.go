package jobdef

import "umix/internal/job"

type CleanupExpiredUploads struct{}

func (c *CleanupExpiredUploads) Key() job.Key {
	return "media.uploads.cleanup_expired"
}
