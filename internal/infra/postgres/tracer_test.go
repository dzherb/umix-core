package postgres_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/tracelog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/infra/postgres"
	"umix/internal/logger"
	"umix/internal/testkit"
)

func TestSlogTraceLogger_CtxLoggerPriority(t *testing.T) {
	t.Parallel()

	mh1 := testkit.NewSlogHandler()
	mh2 := testkit.NewSlogHandler()

	log1 := slog.New(mh1)
	log2 := slog.New(mh2)

	traceLog := postgres.NewTraceLogger(log1)

	traceLog.Log(
		context.Background(),
		tracelog.LogLevelError,
		"test error",
		nil,
	)

	require.Equal(t, 1, len(mh1.Records()))
	assert.Equal(t, "test error", mh1.Records()[0].Message)

	ctx := logger.ContextWithLogger(context.Background(), log2)

	traceLog.Log(ctx, tracelog.LogLevelError, "test error 2", nil)

	assert.Equal(
		t,
		1,
		len(mh1.Records()),
		"log1 shouldn't be used when there is a logger in ctx",
	)
	require.Equal(t, 1, len(mh2.Records()))
	assert.Equal(t, "test error 2", mh2.Records()[0].Message)
}
