package repository_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"

	"github.com/google/uuid"

	"umix/internal/repository"
)

func (suite *PGRepositoryTestSuite) TestAuthSessionsRepository_CreateSession_OK() {
	userRepo := repository.NewUsersRepository(suite.pgPool)
	user, err := userRepo.CreateUser(context.Background())

	suite.Require().NoError(err)

	sessionsRepo := repository.NewAuthSessionsRepository(suite.pgPool)

	sum := sha256.Sum256([]byte("test-token"))
	tokenHash := hex.EncodeToString(sum[:])

	_, err = sessionsRepo.CreateSessionWithID(
		context.Background(),
		repository.CreateSessionWithIDParams{
			ID:               uuid.New(),
			UserID:           user.ID,
			RefreshTokenHash: tokenHash,
			UserAgent:        "test",
			IP:               netip.MustParseAddr("127.0.0.1"),
		},
	)

	suite.NoError(err)
}
