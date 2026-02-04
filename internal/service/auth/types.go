package auth

import (
	"context"

	"github.com/jackc/pgx/v5"

	"umix/internal/domain/model"
	"umix/internal/repository"
)

type db interface {
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}

type usersRepository interface {
	FindUserByCredentials(
		ctx context.Context,
		email, password string,
	) (*model.User, error)
}

type sessionsRepository interface {
	CreateSessionWithID(
		ctx context.Context,
		params repository.CreateSessionWithIDParams,
	) (*model.Session, error)
	LockActiveSession(
		ctx context.Context,
		params repository.LockActiveSessionParams,
	) (*model.Session, error)
	RefreshSession(
		ctx context.Context,
		params repository.RefreshAuthSessionParams,
	) error
	RevokeSession(
		ctx context.Context,
		params repository.RevokeAuthSessionParams,
	) error
}
