package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"umix/internal/repository/query/gen"
)

type postgresRepository struct {
	db PGPool
}

func (r *postgresRepository) txAwareQueries(
	ctx context.Context,
) *pgquery.Queries {
	if tx, ok := TxFromContext(ctx); ok {
		return r.queries().WithTx(tx)
	}

	return r.queries()
}

func (r *postgresRepository) queries() *pgquery.Queries {
	return pgquery.New(r.db)
}

func newRepository(db PGPool) postgresRepository {
	return postgresRepository{
		db: db,
	}
}

type PGPool = *pgxpool.Pool

type txKey struct{}

func TxContext(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}
