package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/suite"

	"umix/internal/testkit"
)

type SchemaTestSuite struct {
	testkit.MigratedPostgresContainerTestSuite

	db *pgx.Conn
}

func (suite *SchemaTestSuite) SetupSuite() {
	suite.MigratedPostgresContainerTestSuite.SetupSuite()

	db, err := pgx.Connect(context.Background(), suite.PostgresDSN)
	if err != nil {
		panic("failed to connect to database: " + err.Error())
	}

	suite.db = db
}

func (suite *SchemaTestSuite) TestUpdatedAtTrigger() {
	row := suite.db.QueryRow(
		context.Background(),
		"INSERT INTO users DEFAULT VALUES RETURNING id, created_at, updated_at",
	)

	type userRow struct {
		id        uuid.UUID
		createdAt time.Time
		updatedAt time.Time
	}

	usr := userRow{}
	err := row.Scan(&usr.id, &usr.createdAt, &usr.updatedAt)

	suite.Require().NoError(err)
	suite.Require().NotEmpty(usr.updatedAt)
	suite.Require().True(usr.updatedAt.Equal(usr.createdAt))

	row = suite.db.QueryRow(
		context.Background(),
		"UPDATE users SET id = $1 WHERE id = $1 RETURNING id, created_at, updated_at",
		usr.id,
	)

	updatedUsr := userRow{}
	err = row.Scan(&updatedUsr.id, &updatedUsr.createdAt, &updatedUsr.updatedAt)

	suite.Require().NoError(err)
	suite.Require().True(
		updatedUsr.updatedAt.Equal(usr.updatedAt),
		"should not update updated_at if nothing changed",
	)

	row = suite.db.QueryRow(
		context.Background(),
		"UPDATE users SET id = uuidv7() WHERE id = $1 RETURNING id, created_at, updated_at",
		usr.id,
	)

	err = row.Scan(&updatedUsr.id, &updatedUsr.createdAt, &updatedUsr.updatedAt)

	suite.Require().NoError(err)
	suite.Require().True(updatedUsr.updatedAt.After(usr.updatedAt))
}

func TestSchema(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(SchemaTestSuite))
}
