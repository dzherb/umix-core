package postgres_test

import (
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/suite"

	pgmigrations "umix/internal/infra/postgres/migrations"
	"umix/internal/testkit"
)

type MigrationsTestSuite struct {
	testkit.PostgresContainerTestSuite
}

func (suite *MigrationsTestSuite) TestStairway() {
	goose.SetBaseFS(pgmigrations.FS)

	_ = goose.SetDialect("postgres")

	const migrationsDir = "."

	migrations, err := goose.CollectMigrations(
		migrationsDir,
		0,
		goose.MaxVersion,
	)
	suite.Require().NoError(err)

	db, err := sql.Open("pgx", suite.PostgresDSN)
	suite.Require().NoError(err)

	for _, m := range migrations {
		err := goose.UpTo(db, migrationsDir, m.Version)
		suite.Require().NoError(err)

		// down by one
		err = goose.Down(db, migrationsDir)
		suite.Require().NoError(err)

		err = goose.UpTo(db, migrationsDir, m.Version)
		suite.Require().NoError(err)

		err = goose.Reset(db, migrationsDir)
		suite.Require().NoError(err)
	}
}

func TestMigrationsTestSuite(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(MigrationsTestSuite))
}
