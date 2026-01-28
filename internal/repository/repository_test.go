package repository_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/suite"

	"umix/internal/testkit"
)

type PGRepositoryTestSuite struct {
	testkit.MigratedPostgresContainerTestSuite

	pgPool *pgxpool.Pool
}

func (suite *PGRepositoryTestSuite) BeforeTest(_, _ string) {
	var err error

	suite.pgPool, err = pgxpool.New(context.Background(), suite.PostgresDSN)
	if err != nil {
		suite.T().Fatal(err)
	}
}

func (suite *PGRepositoryTestSuite) AfterTest(_, _ string) {
	suite.pgPool.Close()
	suite.pgPool = nil
}

func TestRepository(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(PGRepositoryTestSuite))
}
