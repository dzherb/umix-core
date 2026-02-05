package handler

import (
	"context"

	"umix/internal/job/jobdef"
)

type CheckMediaFileHandler struct{}

func NewCheckMediaFileHandler() *CheckMediaFileHandler {
	return &CheckMediaFileHandler{}
}

func (h *CheckMediaFileHandler) Handle(
	_ context.Context,
	_ *jobdef.CheckMediaFile,
) error {
	// It's a noop now, but eventually the following checks
	// will be implemented:
	// 1. Security scan
	// 2. There's no illegal or harmful stuff
	//
	// If any of the check fails, the file's status
	// will be set to "blocked", making it not available.
	return nil
}
