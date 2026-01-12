package app

import (
	"context"
	"fmt"
	"log/slog"
	stdhttp "net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/tracelog"
	"github.com/knadh/koanf/v2"

	"umix/internal/infra/logger"
	"umix/internal/infra/postgres"
	"umix/internal/transport/rest"
	"umix/internal/transport/rest/handler"
)

type Starter interface {
	Start(ctx context.Context, cfg *koanf.Koanf) error
}

type Reloadable interface {
	Reload(ctx context.Context, cfg *koanf.Koanf) error
}

type Stopper interface {
	Stop(ctx context.Context) error
}

type InstanceLifecycle struct {
	instanceProvider *Provider[string]
}

func NewInstance() (*InstanceLifecycle, *Provider[string]) {
	instanceProvider := &Provider[string]{}

	return &InstanceLifecycle{
		instanceProvider: instanceProvider,
	}, instanceProvider
}

func (c *InstanceLifecycle) Start(ctx context.Context, _ *koanf.Koanf) error {
	c.instanceProvider.Set(CurrentInstance(ctx))

	return nil
}

func (c *InstanceLifecycle) Reload(ctx context.Context, _ *koanf.Koanf) error {
	c.instanceProvider.Set(CurrentInstance(ctx))

	return nil
}

type LogLifecycle struct {
	log *Provider[*slog.Logger]

	currOpt logger.Options
}

func NewLog(log *slog.Logger) (*LogLifecycle, *Provider[*slog.Logger]) {
	logProvider := &Provider[*slog.Logger]{}
	logProvider.Set(log)

	return &LogLifecycle{
		log: logProvider,
	}, logProvider
}

func (c *LogLifecycle) Start(_ context.Context, cfg *koanf.Koanf) error {
	opt, err := loggerOptions(cfg)
	if err != nil {
		return err
	}

	logger.ApplyOptions(c.log.Get(), opt)

	c.currOpt = opt

	return nil
}

func (c *LogLifecycle) Reload(_ context.Context, cfg *koanf.Koanf) error {
	opt, err := loggerOptions(cfg)
	if err != nil {
		return err
	}

	if c.currOpt.Equals(opt) {
		return nil
	}

	c.log.Get().Debug("applying new logger options")

	logger.ApplyOptions(c.log.Get(), opt)

	c.currOpt = opt

	return nil
}

type DBLifecycle struct {
	log *Provider[*slog.Logger]
	db  *Provider[*pgxpool.Pool]

	currLvl   tracelog.LogLevel
	currPgCfg postgres.Config
}

func NewDB(
	log *Provider[*slog.Logger],
) (*DBLifecycle, *Provider[*pgxpool.Pool]) {
	dbProvider := &Provider[*pgxpool.Pool]{}

	return &DBLifecycle{
		log: log, db: dbProvider,
	}, dbProvider
}

func (c *DBLifecycle) Start(ctx context.Context, cfg *koanf.Koanf) error {
	return c.build(ctx, cfg)
}

func (c *DBLifecycle) Reload(ctx context.Context, cfg *koanf.Koanf) error {
	return c.build(ctx, cfg)
}

func (c *DBLifecycle) Stop(_ context.Context) error {
	if c.db.IsSet() {
		c.log.Get().Debug("closing postgres connection pool")
		c.db.Get().Close()
	}

	return nil
}

func (c *DBLifecycle) build(ctx context.Context, cfg *koanf.Koanf) error {
	lvl, err := postgresTraceLevel(cfg)
	if err != nil {
		return err
	}

	pgCfg, err := postgresConfig(cfg)
	if err != nil {
		return err
	}

	if c.db.IsSet() && c.currLvl == lvl && c.currPgCfg.Equals(pgCfg) {
		return nil
	}

	tracer := postgres.NewQueryTracer(c.log.Get(), lvl)

	pool, err := postgres.NewPool(ctx, pgCfg, tracer)
	if err != nil {
		return fmt.Errorf(
			"failed to create a postgres connection pool: %w",
			err,
		)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return err
	}

	old := c.db.Swap(pool)
	if old != nil {
		old.Close()
	}

	c.currLvl = lvl
	c.currPgCfg = pgCfg

	return nil
}

type ServerLifecycle struct {
	instance *Provider[string]
	log      *Provider[*slog.Logger]
	db       *Provider[*pgxpool.Pool]

	currServerCfg rest.ServerConfig
	currAPICfg    rest.APIConfig

	server *rest.Server
}

func NewServer(
	instance *Provider[string],
	log *Provider[*slog.Logger],
	db *Provider[*pgxpool.Pool],
) *ServerLifecycle {
	return &ServerLifecycle{
		instance: instance,
		log:      log,
		db:       db,
	}
}

func (c *ServerLifecycle) Start(ctx context.Context, cfg *koanf.Koanf) error {
	err := c.build(cfg)
	if err != nil {
		return err
	}

	log := c.log.Get()

	go func() {
		log.Info(
			"starting http server",
			slog.String("address", c.server.Addr()),
		)

		err := c.server.Serve()
		if err != nil {
			PropagateFatalError(ctx, err)
		}
	}()

	return nil
}

func (c *ServerLifecycle) Reload(_ context.Context, cfg *koanf.Koanf) error {
	newApiCfg := apiConfig(cfg)

	newServerCfg, err := serverConfig(cfg)
	if err != nil {
		return err
	}

	log := c.log.Get()

	if !c.currServerCfg.Equals(newServerCfg) {
		log.Warn(
			"http server hot reload is not supported yet, skipping new config values",
		)
	}

	if c.currAPICfg.Equals(newApiCfg) {
		return nil
	}

	log.Debug("swapping http server handler")
	c.server.SwapHandler(c.buildAPIHandler(log, newApiCfg, c.instance))

	c.currAPICfg = newApiCfg

	return nil
}

func (c *ServerLifecycle) Stop(ctx context.Context) error {
	if c.server != nil {
		c.log.Get().Debug("shutting down http server")

		return c.server.Shutdown(ctx)
	}

	return nil
}

func (c *ServerLifecycle) build(cfg *koanf.Koanf) error {
	serverCfg, err := serverConfig(cfg)
	if err != nil {
		return err
	}

	apiCfg := apiConfig(cfg)

	log := c.log.Get()

	h := c.buildAPIHandler(log, apiCfg, c.instance)
	server := rest.NewServer(log, h, serverCfg)

	c.currServerCfg = serverCfg
	c.currAPICfg = apiCfg
	c.server = server

	return nil
}

func (c *ServerLifecycle) buildAPIHandler(
	log *slog.Logger,
	cfg rest.APIConfig,
	instance *Provider[string],
) stdhttp.Handler {
	return rest.RootHandler(
		log,
		handler.NewServerInterface(
			handler.NewPingHandler(log, instance),
		),
		cfg,
	)
}
