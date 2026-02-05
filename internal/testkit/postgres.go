package testkit

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"umix/internal/logger"
)

const PGVersion = "18.1"

type PostgresContainerTestSuite struct {
	suite.Suite

	pgContainer *postgres.PostgresContainer

	PostgresDSN string
}

var _ suite.SetupAllSuite = new(PostgresContainerTestSuite)
var _ suite.TearDownAllSuite = new(PostgresContainerTestSuite)

func (suite *PostgresContainerTestSuite) SetupSuite() {
	pgContainer, err := postgres.Run(
		context.Background(),
		"postgres:"+PGVersion,
		postgres.WithDatabase("go_test"),
		postgres.WithUsername("test_user"),
		postgres.WithPassword("password"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		panic("failed to start postgres container: " + err.Error())
	}

	dsn, err := pgContainer.ConnectionString(context.Background())
	if err != nil {
		panic("failed to build postgres connection string: " + err.Error())
	}

	suite.pgContainer = pgContainer
	suite.PostgresDSN = dsn
}

func (suite *PostgresContainerTestSuite) TearDownSuite() {
	err := suite.pgContainer.Terminate(context.Background())
	if err != nil {
		panic("failed to terminate container: " + err.Error())
	}
}

type MigratedPostgresContainerTestSuite struct {
	PostgresContainerTestSuite
}

var _ suite.TearDownTestSuite = new(MigratedPostgresContainerTestSuite)

const migratedSnapshotName = "migrated_db"

func (suite *MigratedPostgresContainerTestSuite) SetupSuite() {
	suite.PostgresContainerTestSuite.SetupSuite()

	_ = goose.SetDialect("postgres")

	goose.SetBaseFS(MigrationsFS(suite.T()))
	goose.SetLogger(logger.SlogToStdLog(logger.Noop, 0))

	db, err := sql.Open("pgx", suite.PostgresDSN)
	if err != nil {
		panic("failed to connect to postgres: " + err.Error())
	}

	err = goose.Up(db, ".")
	if err != nil {
		panic("failed to migrate: " + err.Error())
	}

	err = db.Close()
	if err != nil {
		panic("failed to close postgres connection: " + err.Error())
	}

	err = suite.pgContainer.Snapshot(
		context.Background(),
		postgres.WithSnapshotName(migratedSnapshotName),
	)
	if err != nil {
		panic("failed to snapshot postgres database: " + err.Error())
	}
}

func (suite *MigratedPostgresContainerTestSuite) TearDownTest() {
	err := suite.pgContainer.Restore(
		context.Background(),
		postgres.WithSnapshotName(migratedSnapshotName),
	)
	if err != nil {
		panic("failed to restore database: " + err.Error())
	}
}

func MigrationsFS(t *testing.T) fs.FS {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		panic("unable to determine the current file path")
	}

	return os.DirFS(filepath.Join(
		filepath.Dir(currentFile),
		"../infra/postgres/migrations",
	))
}
