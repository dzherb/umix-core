package repository

import (
	"context"

	"github.com/google/uuid"

	"umix/internal/domain/model"
	"umix/internal/repository/query/gen"
)

type UserRepository struct {
	postgresRepository
}

func NewUserRepository(db PoolProvider) *UserRepository {
	return &UserRepository{
		newRepository(db),
	}
}

func (r *UserRepository) CreateUser(ctx context.Context) (*model.User, error) {
	q := r.txAwareQueries(ctx)

	user, err := q.CreateUser(ctx)
	if err != nil {
		return nil, err
	}

	return mapUser(&user), nil
}

func (r *UserRepository) FindUserByID(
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

func mapUser(user *pgquery.User) *model.User {
	return (*model.User)(user)
}
