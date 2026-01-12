package app_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/v2"
	"github.com/stretchr/testify/suite"

	"umix/internal/app"
	"umix/internal/infra/config"
	"umix/internal/logger"
	"umix/internal/testkit"
)

type DBComponentTestSuite struct {
	testkit.TempPostgresContainerTestSuite
}

const successfulQuery = "SELECT 1"

func (suite *DBComponentTestSuite) TestHotReload() {
	logProvider := &app.Provider[*slog.Logger]{}
	logProvider.Set(logger.Noop)

	lifecycle, dbProvider := app.NewDB(logProvider)

	k := koanf.New(config.KeysDelimiter)
	err := k.Load(confmap.Provider(
		map[string]any{
			"database.postgres.dsn":         suite.PostgresDSN,
			"database.postgres.trace_level": "none",
		},
		config.KeysDelimiter,
	), nil)

	suite.Require().NoError(err)

	err = lifecycle.Start(context.Background(), k)
	suite.Require().NoError(err)

	defer func() {
		err := lifecycle.Stop(context.Background())
		suite.NoError(err)
	}()

	_, err = dbProvider.Get().Exec(context.Background(), successfulQuery)

	suite.Require().NoError(err)

	oldPool := dbProvider.Get()

	tx, err := oldPool.Begin(context.Background())
	suite.Require().NoError(err)
	suite.Require().Same(oldPool, dbProvider.Get())

	defer func() {
		suite.ErrorIs(tx.Rollback(context.Background()), pgx.ErrTxClosed)
	}()

	reloadedCh := make(chan struct{})

	newK := koanf.New(config.KeysDelimiter)
	err = newK.Load(confmap.Provider(
		map[string]any{
			"database.postgres.dsn":         suite.PostgresDSN,
			"database.postgres.trace_level": "trace",
		},
		config.KeysDelimiter,
	), nil)

	suite.Require().NoError(err)

	go func() {
		err = lifecycle.Reload(context.Background(), newK)
		suite.Require().NoError(err)

		reloadedCh <- struct{}{}
	}()

	time.Sleep(50 * time.Millisecond)

	suite.Require().NotSame(
		oldPool,
		dbProvider.Get(),
		"underlying pool should change",
	)

	select {
	case <-reloadedCh:
		suite.Fail("reload should wait for existing connections to close")
	default:
	}

	_, err = dbProvider.Get().Exec(context.Background(), successfulQuery)
	suite.NoError(err, "reloaded pool should be usable")

	err = tx.Commit(context.Background())
	suite.Require().NoError(
		err,
		"previously acquired connections from old pool should still be usable",
	)

	select {
	case <-reloadedCh:
	case <-time.After(time.Second):
		suite.Fail("reload should finish after all old pool connections close")
	}

	_, err = oldPool.Exec(context.Background(), successfulQuery)
	suite.Error(err, "new queries from old pool should fail")

	_, err = dbProvider.Get().Exec(context.Background(), successfulQuery)
	suite.NoError(err)
}

func TestDBComponentSuite(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(DBComponentTestSuite))
}
