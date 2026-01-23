package app

import (
	"context"
	"fmt"
	"log/slog"
	stdhttp "net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/knadh/koanf/v2"

	"umix/internal/infra/logger"
	minioInfra "umix/internal/infra/minio"
	"umix/internal/infra/postgres"
	"umix/internal/repository"
	"umix/internal/service/drive"
	"umix/internal/transport/rest"
	"umix/internal/transport/rest/handler"
)

type Starter interface {
	Start(ctx context.Context, cfg *koanf.Koanf) error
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
	c.instanceProvider.Set(Instance(ctx))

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

type DBLifecycle struct {
	log *Provider[*slog.Logger]
	db  *Provider[*pgxpool.Pool]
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
	lvl, err := postgresTraceLevel(cfg)
	if err != nil {
		return err
	}

	pgCfg, err := postgresConfig(cfg)
	if err != nil {
		return err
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

	return nil
}

func (c *DBLifecycle) Stop(_ context.Context) error {
	if c.db.IsSet() {
		c.log.Get().Debug("closing postgres connection pool")
		c.db.Get().Close()
	}

	return nil
}

type ServerLifecycle struct {
	instance     *Provider[string]
	log          *Provider[*slog.Logger]
	db           *Provider[*pgxpool.Pool]
	driveService *Provider[*drive.Drive]

	server *rest.Server
}

func NewServer(
	instance *Provider[string],
	log *Provider[*slog.Logger],
	db *Provider[*pgxpool.Pool],
	driveService *Provider[*drive.Drive],
) *ServerLifecycle {
	return &ServerLifecycle{
		instance:     instance,
		log:          log,
		db:           db,
		driveService: driveService,
	}
}

func (c *ServerLifecycle) Start(ctx context.Context, cfg *koanf.Koanf) error {
	serverCfg, err := serverConfig(cfg)
	if err != nil {
		return err
	}

	apiCfg := apiConfig(cfg)

	log := c.log.Get()

	h := c.buildAPIHandler(
		log,
		apiCfg,
		c.instance.Get(),
		c.driveService.Get(),
	)

	server := rest.NewServer(log, h, serverCfg)

	c.server = server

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

func (c *ServerLifecycle) Stop(ctx context.Context) error {
	if c.server != nil {
		c.log.Get().Debug("shutting down http server")

		return c.server.Shutdown(ctx)
	}

	return nil
}

func (c *ServerLifecycle) buildAPIHandler(
	log *slog.Logger,
	cfg rest.APIConfig,
	instance string,
	driveService *drive.Drive,
) stdhttp.Handler {
	return rest.RootHandler(
		log,
		handler.NewAPI(
			handler.NewPingHandler(instance),
			handler.NewMediaHandler(driveService),
		),
		cfg,
	)
}

type DriveLifecycle struct {
	log           *Provider[*slog.Logger]
	db            *Provider[*pgxpool.Pool]
	driveProvider *Provider[*drive.Drive]
}

func NewDrive(
	log *Provider[*slog.Logger],
	db *Provider[*pgxpool.Pool],
) (*DriveLifecycle, *Provider[*drive.Drive]) {
	driveProvider := &Provider[*drive.Drive]{}

	return &DriveLifecycle{
		log:           log,
		db:            db,
		driveProvider: driveProvider,
	}, driveProvider
}

func (c *DriveLifecycle) Start(ctx context.Context, cfg *koanf.Koanf) error {
	s3Cfg, err := s3Config(cfg)
	if err != nil {
		return err
	}

	minioClient, err := minioInfra.NewMinioClient(
		ctx,
		c.log.Get(),
		s3Cfg,
	)
	if err != nil {
		return err
	}

	db := c.db.Get()

	c.driveProvider.Set(
		drive.New(
			c.log.Get(),
			drive.NewS3Client(minioClient),
			db,
			repository.NewMediaFilesRepository(db),
		),
	)

	return nil
}
