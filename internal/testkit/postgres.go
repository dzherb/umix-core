package testkit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"
	"github.com/stretchr/testify/suite"
)

const PGVersion = "18.1"

type TempPostgresContainerTestSuite struct {
	suite.Suite

	pgContainer *dockertest.Resource

	PostgresDSN string
}

var _ suite.SetupAllSuite = new(TempPostgresContainerTestSuite)
var _ suite.TearDownAllSuite = new(TempPostgresContainerTestSuite)

func (suite *TempPostgresContainerTestSuite) SetupSuite() {
	dockerPool, err := dockertest.NewPool("")
	if err != nil {
		panic(fmt.Errorf("failed to construct docker pool: %w", err))
	}

	err = dockerPool.Client.Ping()
	if err != nil {
		panic(fmt.Errorf("failed to connect to Docker: %w", err))
	}

	container, err := dockerPool.RunWithOptions(
		&dockertest.RunOptions{
			Repository: "postgres",
			Tag:        PGVersion,
			Env: []string{
				"POSTGRES_DB=go_test",
				"POSTGRES_PASSWORD=password",
				"listen_addresses='*'",
			},
		}, func(config *docker.HostConfig) {
			config.AutoRemove = true
			config.RestartPolicy = docker.RestartPolicy{Name: "no"}
		})
	if err != nil {
		panic(fmt.Errorf("failed to start postgres container: %w", err))
	}

	postgresDSN := fmt.Sprintf(
		"postgres://postgres:password@%s/go_test?sslmode=disable",
		container.GetHostPort("5432/tcp"),
	)

	suite.T().Log("connecting to postgres on " + postgresDSN)

	var conn *pgx.Conn

	const waitTime = 10 * time.Second

	dockerPool.MaxWait = waitTime

	err = dockerPool.Retry(func() error {
		conn, err = pgx.Connect(context.Background(), postgresDSN)
		if err != nil {
			return err
		}

		return conn.Ping(context.Background())
	})
	if err != nil {
		panic(fmt.Errorf("failed to connect to postgres: %w", err))
	}

	suite.pgContainer = container
	suite.PostgresDSN = postgresDSN
}

func (suite *TempPostgresContainerTestSuite) TearDownSuite() {
	err := suite.pgContainer.Close()
	if err != nil {
		panic(fmt.Errorf("failed to purge postgres container: %w", err))
	}
}
