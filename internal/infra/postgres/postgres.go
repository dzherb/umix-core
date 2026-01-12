package postgres

import (
	"context"
	"reflect"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	DSN              string
	StatementTimeout time.Duration
}

func (c Config) Equals(other Config) bool {
	return reflect.DeepEqual(c, other)
}

func NewPool(
	ctx context.Context,
	cfg Config,
	tracer pgx.QueryTracer,
) (*pgxpool.Pool, error) {
	var err error

	pgxCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, err
	}

	pgxCfg.ConnConfig.Tracer = tracer

	pgxCfg.AfterConnect = multiAfterConnect(
		setStatementTimeout(cfg.StatementTimeout),
	)

	pool, err := pgxpool.NewWithConfig(ctx, pgxCfg)
	if err != nil {
		return nil, err
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()

		return nil, err
	}

	return pool, nil
}

type afterConnectCb func(ctx context.Context, conn *pgx.Conn) error

func multiAfterConnect(funcs ...afterConnectCb) afterConnectCb {
	return func(ctx context.Context, conn *pgx.Conn) error {
		for _, f := range funcs {
			if err := f(ctx, conn); err != nil {
				return err
			}
		}

		return nil
	}
}

func setStatementTimeout(timeout time.Duration) afterConnectCb {
	return func(ctx context.Context, conn *pgx.Conn) error {
		if timeout == 0 {
			return nil
		}

		t := strconv.FormatFloat(timeout.Seconds(), 'f', -1, 64)
		_, err := conn.Exec(
			ctx,
			"SET statement_timeout = '"+t+"s'",
		)

		return err
	}
}
