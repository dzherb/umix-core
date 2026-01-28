package handler_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	jobHandler "umix/internal/job/handler"
	"umix/internal/job/jobdef"
	"umix/internal/logger"
)

func TestPingJobHandler_OK(t *testing.T) {
	t.Parallel()

	h := jobHandler.NewPingHandler(logger.Noop)
	err := h.Handle(
		context.Background(),
		&jobdef.Ping{OK: true},
	)

	assert.NoError(t, err)
}

func TestPingJobHandler_Error(t *testing.T) {
	t.Parallel()

	h := jobHandler.NewPingHandler(logger.Noop)
	err := h.Handle(
		context.Background(),
		&jobdef.Ping{OK: false},
	)

	assert.Error(t, err)
}
