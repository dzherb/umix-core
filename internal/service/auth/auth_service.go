package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/pkg/secret"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionNotFound    = errors.New("session not found")
)

const (
	AccessTokenTTL  = 10 * time.Minute
	RefreshTokenTTL = 24 * 30 * time.Hour
)

type Config struct {
	AccessTokenSecret  secret.Secret
	RefreshTokenSecret secret.Secret
}

type Auth struct {
	log          *slog.Logger
	db           db
	usersRepo    usersRepository
	sessionsRepo sessionsRepository

	cfg Config
}

func New(
	log *slog.Logger,
	db db,
	usersRepo usersRepository,
	sessionsRepo sessionsRepository,
	cfg Config,
) *Auth {
	return &Auth{
		log:          log,
		db:           db,
		usersRepo:    usersRepo,
		sessionsRepo: sessionsRepo,
		cfg:          cfg,
	}
}

type CreateSessionParams struct {
	Email     string
	Password  string
	UserAgent string
	IP        string
}

func (a *Auth) CreateSession(
	ctx context.Context,
	params CreateSessionParams,
) (*model.TokenPair, error) {
	// todo this is just for testing, should implement FindByCredentials
	id, err := uuid.Parse(params.Password)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	user, err := a.usersRepo.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrInvalidCredentials
		}

		return nil, err
	}

	sessionID, _ := uuid.NewV7()

	tokenPair, err := a.issueTokenPair(user.ID, sessionID)
	if err != nil {
		return nil, err
	}

	_, err = a.sessionsRepo.CreateSessionWithID(
		ctx,
		repository.CreateSessionWithIDParams{
			ID:               sessionID,
			UserID:           user.ID,
			RefreshTokenHash: hashRefreshToken(tokenPair.RefreshToken),
			// Store UserAgent and IP for analytics
			UserAgent: params.UserAgent,
			IP:        params.IP,
		},
	)
	if err != nil {
		return nil, err
	}

	return tokenPair, nil
}

type RefreshSessionParams struct {
	RefreshToken string
	UserAgent    string
	IP           string
}

func (a *Auth) RefreshSession( //nolint:funlen
	ctx context.Context,
	params RefreshSessionParams,
) (*model.TokenPair, error) {
	token, err := a.ValidateRefreshToken(params.RefreshToken)
	if err != nil {
		return nil, err
	}

	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin RefreshSession transaction: %w", err)
	}

	defer func() {
		err := tx.Rollback(ctx)
		if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			a.log.ErrorContext(
				ctx, "error rolling back RefreshSession transaction",
				logger.ErrorAttr(err),
			)
		}
	}()

	session, err := a.sessionsRepo.LockActiveSession(
		repository.TxContext(ctx, tx),
		repository.LockActiveSessionParams{
			ID:               token.SessionID,
			RefreshTokenHash: hashRefreshToken(params.RefreshToken),
			MaxIdle:          RefreshTokenTTL,
		},
	)
	if err != nil {
		if errors.Is(err, repository.ErrAuthSessionNotFound) {
			return nil, ErrSessionNotFound
		}

		return nil, err
	}

	a.logUserAgentAnomalies(ctx, params, session)

	tokenPair, err := a.issueTokenPair(session.UserID, session.ID)
	if err != nil {
		return nil, err
	}

	err = a.sessionsRepo.RefreshSession(
		repository.TxContext(ctx, tx),
		repository.RefreshAuthSessionParams{
			ID:               token.SessionID,
			RefreshTokenHash: hashRefreshToken(tokenPair.RefreshToken),
			IP:               params.IP,
		},
	)
	if err != nil {
		return nil, err
	}

	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("commit RefreshSession transaction: %w", err)
	}

	return tokenPair, nil
}

type RevokeSessionParams struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

func (a *Auth) RevokeSession(
	ctx context.Context,
	params RevokeSessionParams,
) error {
	err := a.sessionsRepo.RevokeSession(
		ctx,
		repository.RevokeAuthSessionParams{
			ID:     params.SessionID,
			UserID: params.UserID,
		},
	)
	if err != nil {
		if errors.Is(err, repository.ErrAuthSessionNotFound) {
			return ErrSessionNotFound
		}
	}

	return nil
}

func (a *Auth) ValidateAccessToken(token string) (*TokenParsed, error) {
	return validateToken(token, a.cfg.AccessTokenSecret.UnsafeString())
}

func (a *Auth) ValidateRefreshToken(token string) (*TokenParsed, error) {
	return validateToken(token, a.cfg.RefreshTokenSecret.UnsafeString())
}

func (a *Auth) issueTokenPair(
	userID, sessionID uuid.UUID,
) (*model.TokenPair, error) {
	accessToken, err := issueToken(
		a.cfg.AccessTokenSecret.UnsafeString(),
		userID,
		sessionID,
		AccessTokenTTL,
	)
	if err != nil {
		return nil, err
	}

	refreshToken, err := issueToken(
		a.cfg.RefreshTokenSecret.UnsafeString(),
		userID,
		sessionID,
		RefreshTokenTTL,
	)
	if err != nil {
		return nil, err
	}

	return &model.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

func (a *Auth) logUserAgentAnomalies(
	ctx context.Context,
	params RefreshSessionParams,
	session *model.Session,
) {
	if params.IP != session.IP {
		a.log.InfoContext(
			ctx,
			"session IP changed",
			slog.String("ip_new", params.IP),
			slog.String("ip_last", session.IP),
			slog.String("user_id", session.UserID.String()),
			slog.String("session_id", session.ID.String()),
		)
	}

	if params.UserAgent != session.UserAgent {
		// This should be a rare case
		a.log.WarnContext(
			ctx,
			"session user agent changed",
			slog.String("user_agent_new", params.UserAgent),
			slog.String("user_agent_last", session.UserAgent),
			slog.String("user_id", session.UserID.String()),
			slog.String("session_id", session.ID.String()),
		)
	}
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
