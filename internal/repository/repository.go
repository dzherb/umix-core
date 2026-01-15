package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"umix/internal/repository/query/gen"
)

type postgresRepository struct {
	db PoolProvider
}

func (r *postgresRepository) txAwareQueries(
	ctx context.Context,
) *pgquery.Queries {
	if tx, ok := TxFromCtx(ctx); ok {
		return r.queries().WithTx(tx)
	}

	return r.queries()
}

func (r *postgresRepository) queries() *pgquery.Queries {
	return pgquery.New(r.pool())
}

func (r *postgresRepository) pool() *pgxpool.Pool {
	return r.db.Get()
}

func newRepository(db PoolProvider) postgresRepository {
	return postgresRepository{
		db: db,
	}
}

type PoolProvider interface {
	Get() *pgxpool.Pool
}

type txKey struct{}

func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

func TxFromCtx(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}
