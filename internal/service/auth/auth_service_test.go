package auth_test

import (
	"context"
	"net/netip"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/service/auth"
	"umix/internal/testkit"
	"umix/pkg/secret"
)

func testConfig() auth.Config {
	return auth.Config{
		AccessTokenSecret:  secret.New("test1"),
		RefreshTokenSecret: secret.New("test2"),
	}
}

func TestAuth_CreateSession_OK(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	user := &model.User{
		ID: uuid.New(),
	}

	usersRepo := newMockUsersRepository(t)
	sessionsRepo := newMockSessionsRepository(t)

	usersRepo.EXPECT().
		FindUserByCredentials(
			ctx,
			"a@b.c",
			"pass",
		).
		Return(user, nil)

	sessionsRepo.EXPECT().
		CreateSessionWithID(ctx, mock.Anything).
		Return(&model.Session{}, nil)

	authService := auth.New(
		logger.Noop,
		nil,
		usersRepo,
		sessionsRepo,
		testConfig(),
	)

	pair, err := authService.CreateSession(
		ctx,
		auth.CreateSessionParams{
			Email:     "a@b.c",
			Password:  "pass",
			UserAgent: "ua",
			IP:        netip.MustParseAddr("1.1.1.1"),
		},
	)

	require.NoError(t, err)
	require.NotNil(t, pair)
	require.NotEmpty(t, pair.AccessToken)
	require.NotEmpty(t, pair.RefreshToken)
}

func TestAuth_RefreshSession_OK(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	userID := uuid.New()
	sessionID := uuid.New()

	cfg := testConfig()
	refreshToken, _ := auth.IssueToken(
		cfg.RefreshTokenSecret.UnsafeString(),
		userID,
		sessionID,
		auth.RefreshTokenTTL,
	)

	session := &model.Session{
		ID:        sessionID,
		UserID:    userID,
		IP:        netip.MustParseAddr("1.1.1.1"),
		UserAgent: "ua",
	}

	usersRepo := newMockUsersRepository(t)
	sessionsRepo := newMockSessionsRepository(t)
	db := newMockDB(t)
	tx := testkit.NewMockTx(t)

	db.EXPECT().
		BeginTx(ctx, pgx.TxOptions{}).
		Return(tx, nil)

	commitCall := tx.EXPECT().
		Commit(ctx).
		Return(nil).
		Once()

	tx.EXPECT().
		Rollback(ctx).
		Return(pgx.ErrTxClosed).
		NotBefore(commitCall)

	sessionsRepo.EXPECT().
		LockActiveSession(
			testkit.MatchedByTXContext,
			mock.Anything,
		).
		Return(session, nil)

	sessionsRepo.EXPECT().
		RefreshSession(
			testkit.MatchedByTXContext,
			mock.Anything,
		).
		Return(nil)

	authService := auth.New(
		logger.Noop,
		db,
		usersRepo,
		sessionsRepo,
		cfg,
	)

	pair, err := authService.RefreshSession(
		ctx,
		auth.RefreshSessionParams{
			RefreshToken: refreshToken,
			UserAgent:    "ua",
			IP:           netip.MustParseAddr("1.1.1.1"),
		},
	)

	require.NoError(t, err)
	require.NotNil(t, pair)
}

func TestAuth_RefreshSession_SessionNotFound(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	cfg := testConfig()
	refreshToken, _ := auth.IssueToken(
		cfg.RefreshTokenSecret.UnsafeString(),
		uuid.New(),
		uuid.New(),
		auth.RefreshTokenTTL,
	)

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	sessionsRepo := newMockSessionsRepository(t)

	db.EXPECT().
		BeginTx(ctx, mock.Anything).
		Return(tx, nil)

	tx.EXPECT().Rollback(ctx).Return(nil)

	sessionsRepo.
		EXPECT().
		LockActiveSession(
			testkit.MatchedByTXContext,
			mock.Anything,
		).
		Return(nil, repository.ErrAuthSessionNotFound)

	authService := auth.New(
		logger.Noop,
		db,
		nil,
		sessionsRepo,
		cfg,
	)

	_, err := authService.RefreshSession(
		ctx, auth.RefreshSessionParams{
			RefreshToken: refreshToken,
		},
	)

	require.ErrorIs(t, err, auth.ErrSessionNotFound)
}

func TestAuth_RevokeSession_OK(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	userID := uuid.New()
	sessionID := uuid.New()

	sessionsRepo := newMockSessionsRepository(t)

	sessionsRepo.
		EXPECT().
		RevokeSession(
			ctx,
			repository.RevokeAuthSessionParams{
				ID:     sessionID,
				UserID: userID,
			},
		).
		Return(nil)

	authService := auth.New(
		logger.Noop,
		nil,
		nil,
		sessionsRepo,
		testConfig(),
	)

	err := authService.RevokeSession(
		ctx,
		auth.RevokeSessionParams{
			UserID:    userID,
			SessionID: sessionID,
		},
	)

	require.NoError(t, err)
}

func TestAuth_RevokeSession_SessionNotFound(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	userID := uuid.New()
	sessionID := uuid.New()

	sessionsRepo := newMockSessionsRepository(t)

	sessionsRepo.
		EXPECT().
		RevokeSession(
			ctx,
			repository.RevokeAuthSessionParams{
				ID:     sessionID,
				UserID: userID,
			},
		).
		Return(repository.ErrAuthSessionNotFound)

	authService := auth.New(
		logger.Noop,
		nil,
		nil,
		sessionsRepo,
		testConfig(),
	)

	err := authService.RevokeSession(
		ctx,
		auth.RevokeSessionParams{
			UserID:    userID,
			SessionID: sessionID,
		},
	)

	require.ErrorIs(t, err, auth.ErrSessionNotFound)
}
