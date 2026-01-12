package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/suite"

	"umix/internal/infra/postgres"
	"umix/internal/testkit"
)

type PostgresTestSuite struct {
	testkit.TempPostgresContainerTestSuite
}

type mockQueryTracer struct {
	callsCnt uint
}

func (m *mockQueryTracer) TraceQueryStart(
	ctx context.Context,
	_ *pgx.Conn,
	_ pgx.TraceQueryStartData,
) context.Context {
	m.callsCnt++

	return ctx
}

func (m *mockQueryTracer) TraceQueryEnd(
	context.Context,
	*pgx.Conn,
	pgx.TraceQueryEndData,
) {
}

func (m *mockQueryTracer) calls() uint {
	return m.callsCnt
}

const successfulQuery = "SELECT 1"

func (suite *PostgresTestSuite) TestPool() {
	tracer := &mockQueryTracer{}

	pool, err := postgres.NewPool(
		context.Background(),
		postgres.Config{
			DSN: suite.PostgresDSN,
		},
		tracer,
	)

	suite.Require().NoError(err)

	defer pool.Close()

	_, err = pool.Exec(context.Background(), successfulQuery)

	suite.NoError(err)
	suite.GreaterOrEqual(tracer.calls(), uint(1))
}

func (suite *PostgresTestSuite) TestStatementTimeout() {
	pool, err := postgres.NewPool(
		context.Background(),
		postgres.Config{
			DSN:              suite.PostgresDSN,
			StatementTimeout: 100 * time.Millisecond,
		},
		&mockQueryTracer{},
	)

	suite.Require().NoError(err)

	defer pool.Close()

	_, err = pool.Exec(context.Background(), "SELECT pg_sleep(1)")

	suite.Require().Error(err)
	suite.Contains(err.Error(), "statement timeout")
}

func TestPostgresTestSuit(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(PostgresTestSuite))
}
