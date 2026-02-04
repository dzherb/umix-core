package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"umix/internal/domain/model"
	pgquery "umix/internal/repository/query/gen"
)

var (
	ErrAuthSessionNotFound = errors.New("auth session not found")
)

type AuthSessionsRepository struct {
	postgresRepository
}

func NewAuthSessionsRepository(db PGPool) *AuthSessionsRepository {
	return &AuthSessionsRepository{
		newRepository(db),
	}
}

type CreateSessionWithIDParams = pgquery.CreateAuthSessionWithIDParams

func (r *AuthSessionsRepository) CreateSessionWithID(
	ctx context.Context,
	params CreateSessionWithIDParams,
) (*model.Session, error) {
	session, err := r.txAwareQueries(ctx).CreateAuthSessionWithID(ctx, params)
	if err != nil {
		return nil, err
	}

	return mapSession(&session), nil
}

type LockActiveSessionParams = pgquery.LockActiveAuthSessionParams

func (r *AuthSessionsRepository) LockActiveSession(
	ctx context.Context,
	params LockActiveSessionParams,
) (*model.Session, error) {
	session, err := r.txAwareQueries(ctx).LockActiveAuthSession(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.Join(ErrAuthSessionNotFound, err)
		}

		return nil, err
	}

	return mapSession(&session), nil
}

type RefreshAuthSessionParams = pgquery.RefreshAuthSessionParams

func (r *AuthSessionsRepository) RefreshSession(
	ctx context.Context,
	params RefreshAuthSessionParams,
) error {
	return r.txAwareQueries(ctx).RefreshAuthSession(ctx, params)
}

type RevokeAuthSessionParams = pgquery.RevokeAuthSessionParams

func (r *AuthSessionsRepository) RevokeSession(
	ctx context.Context,
	params RevokeAuthSessionParams,
) error {
	rowsAffected, err := r.txAwareQueries(ctx).RevokeAuthSession(ctx, params)
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrAuthSessionNotFound
	}

	return nil
}

func mapSession(session *pgquery.AuthSession) *model.Session {
	return &model.Session{
		ID:            session.ID,
		CreatedAt:     session.CreatedAt,
		UserID:        session.UserID,
		LastRefreshAt: session.LastRefreshAt,
		UserAgent:     session.UserAgent,
		IP:            session.IPLast,
	}
}
