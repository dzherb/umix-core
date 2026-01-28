package handler

import (
	"context"

	"umix/internal/job/jobdef"
)

type cleaner interface {
	CleanupExpiredUploads(ctx context.Context) error
}

type CleanupExpiredUploadsHandler struct {
	cleaner cleaner
}

func NewCleanupExpiredUploadsHandler(
	cleaner cleaner,
) *CleanupExpiredUploadsHandler {
	return &CleanupExpiredUploadsHandler{
		cleaner: cleaner,
	}
}

func (c *CleanupExpiredUploadsHandler) Handle(
	ctx context.Context,
	_ *jobdef.CleanupExpiredUploads,
) error {
	return c.cleaner.CleanupExpiredUploads(ctx)
}
