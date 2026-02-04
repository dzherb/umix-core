package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"umix/internal/domain/model"
	"umix/internal/repository/query/gen"
)

var (
	ErrUserNotFound = errors.New("user not found")
)

type UsersRepository struct {
	postgresRepository
}

func NewUsersRepository(db PGPool) *UsersRepository {
	return &UsersRepository{
		newRepository(db),
	}
}

func (r *UsersRepository) CreateUser(ctx context.Context) (*model.User, error) {
	q := r.txAwareQueries(ctx)

	user, err := q.CreateUser(ctx)
	if err != nil {
		return nil, err
	}

	return mapUser(&user), nil
}

func (r *UsersRepository) FindUserByID(
	ctx context.Context,
	id uuid.UUID,
) (*model.User, error) {
	q := r.txAwareQueries(ctx)

	user, err := q.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}

	return mapUser(&user), nil
}

func (r *UsersRepository) FindUserByCredentials(
	ctx context.Context,
	email, _ string,
) (*model.User, error) {
	// todo temporary just for testing
	id, err := uuid.Parse(email)
	if err != nil {
		return nil, err
	}

	return r.FindUserByID(ctx, id)
}

func mapUser(user *pgquery.User) *model.User {
	return (*model.User)(user)
}
