package postgres_test

import (
	"context"
	"strings"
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

func (suite *SchemaTestSuite) SetupTest() {
	db, err := pgx.Connect(context.Background(), suite.PostgresDSN)
	if err != nil {
		panic("failed to connect to database: " + err.Error())
	}

	suite.db = db
}

func (suite *SchemaTestSuite) TearDownTest() {
	_ = suite.db.Close(context.Background())
	suite.db = nil
}

func (suite *SchemaTestSuite) TestUpdatedAtTrigger() {
	row := suite.db.QueryRow(
		context.Background(),
		"INSERT INTO users DEFAULT VALUES RETURNING id, created_at, updated_at;",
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
		"UPDATE users SET id = $1 WHERE id = $1 RETURNING id, updated_at;",
		usr.id,
	)

	updatedUsr := userRow{}
	err = row.Scan(&updatedUsr.id, &updatedUsr.updatedAt)

	suite.Require().NoError(err)
	suite.Require().True(
		updatedUsr.updatedAt.Equal(usr.updatedAt),
		"should not update updated_at if nothing changed",
	)

	row = suite.db.QueryRow(
		context.Background(),
		"UPDATE users SET id = uuidv7() WHERE id = $1 RETURNING id, updated_at;",
		usr.id,
	)

	err = row.Scan(&updatedUsr.id, &updatedUsr.updatedAt)

	suite.Require().NoError(err)
	suite.Require().True(updatedUsr.updatedAt.After(usr.updatedAt))
}

func (suite *SchemaTestSuite) TestCheckReleaseLinksFunction() {
	cases := []struct {
		name  string
		links []string
		valid bool
	}{
		{
			name:  "valid",
			links: []string{"https://example.com", "https://example2.com"},
			valid: true,
		},
		{
			name:  "empty array",
			links: []string{},
			valid: true,
		},
		{
			name:  "empty link",
			links: []string{"https://example.com", ""},
			valid: false,
		},
		{
			name:  "link too long",
			links: []string{"https://example.com", strings.Repeat("a", 301)},
			valid: false,
		},
	}

	for _, c := range cases {
		suite.Run(c.name, func() {
			row := suite.db.QueryRow(
				context.Background(),
				"SELECT check_release_links(($1)::TEXT[]);",
				c.links,
			)

			var checkRes bool

			err := row.Scan(&checkRes)

			suite.NoError(err)
			suite.Equal(c.valid, checkRes)
		})
	}
}

func TestSchema(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(SchemaTestSuite))
}
