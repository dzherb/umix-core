package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/knadh/koanf/v2"

	loggerInfra "umix/internal/infra/logger"
	minioInfra "umix/internal/infra/minio"
	postgresInfra "umix/internal/infra/postgres"
	"umix/internal/job"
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
	instance *Provider[string]
}

func NewInstance() (*InstanceLifecycle, *Provider[string]) {
	instance := &Provider[string]{}

	return &InstanceLifecycle{
		instance: instance,
	}, instance
}

func (c *InstanceLifecycle) Start(ctx context.Context, _ *koanf.Koanf) error {
	c.instance.Set(Instance(ctx))

	return nil
}

type LogLifecycle struct {
	log *Provider[*slog.Logger]

	currOpt loggerInfra.Options
}

func NewLog(log *slog.Logger) (*LogLifecycle, *Provider[*slog.Logger]) {
	l := &Provider[*slog.Logger]{}
	l.Set(log)

	return &LogLifecycle{
		log: l,
	}, l
}

func (c *LogLifecycle) Start(_ context.Context, cfg *koanf.Koanf) error {
	opt, err := loggerOptions(cfg)
	if err != nil {
		return err
	}

	loggerInfra.ApplyOptions(c.log.Get(), opt)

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
	db := &Provider[*pgxpool.Pool]{}

	return &DBLifecycle{
		log: log, db: db,
	}, db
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

	tracer := postgresInfra.NewQueryTracer(c.log.Get(), lvl)

	pool, err := postgresInfra.NewPool(ctx, pgCfg, tracer)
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

	c.db.Set(pool)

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

	h := rest.RootHandler(
		log,
		handler.NewAPI(
			handler.NewPingHandler(c.instance.Get()),
			handler.NewMediaHandler(c.driveService.Get()),
		),
		apiCfg,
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

type DriveLifecycle struct {
	log   *Provider[*slog.Logger]
	db    *Provider[*pgxpool.Pool]
	drive *Provider[*drive.Drive]
}

func NewDrive(
	log *Provider[*slog.Logger],
	db *Provider[*pgxpool.Pool],
) (*DriveLifecycle, *Provider[*drive.Drive]) {
	d := &Provider[*drive.Drive]{}

	return &DriveLifecycle{
		log:   log,
		db:    db,
		drive: d,
	}, d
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

	c.drive.Set(
		drive.New(
			c.log.Get(),
			drive.NewS3Client(minioClient),
			db,
			repository.NewMediaFilesRepository(db),
		),
	)

	return nil
}

type WorkerPoolJobBackendLifecycle struct {
	log     *Provider[*slog.Logger]
	backend *Provider[job.Backend]
}

type WorkerPoolJobExecutorLifecycle struct {
	backend *Provider[job.Backend]
}

func NewWorkerPoolJobBackend(
	log *Provider[*slog.Logger],
) (
	*WorkerPoolJobBackendLifecycle,
	*WorkerPoolJobExecutorLifecycle,
	*Provider[job.Backend],
) {
	backend := &Provider[job.Backend]{}

	backendLifecycle := &WorkerPoolJobBackendLifecycle{
		log:     log,
		backend: backend,
	}

	jobExecutorLifecycle := &WorkerPoolJobExecutorLifecycle{
		backend: backend,
	}

	return backendLifecycle, jobExecutorLifecycle, backend
}

func (c *WorkerPoolJobBackendLifecycle) Start(
	_ context.Context,
	_ *koanf.Koanf,
) error {
	const (
		workers   = 10
		queueSize = 500
	)

	backend := job.NewWorkerPoolBackend(c.log.Get(), workers, queueSize)

	c.backend.Set(backend)

	return nil
}

func (c *WorkerPoolJobBackendLifecycle) Stop(ctx context.Context) error {
	if c.backend.IsSet() {
		c.log.Get().Debug("shutting down worker pool job backend")

		c.backend.Get().(*job.WorkerPoolBackend).Stop(ctx)
	}

	return nil
}

func (c *WorkerPoolJobExecutorLifecycle) Start(
	_ context.Context,
	_ *koanf.Koanf,
) error {
	c.backend.Get().(*job.WorkerPoolBackend).Start()

	return nil
}

type JobDispatcherLifecycle struct {
	log     *Provider[*slog.Logger]
	backend *Provider[job.Backend]

	dispatcher *Provider[*job.Dispatcher]
}

func NewJobDispatcher(
	log *Provider[*slog.Logger],
	backend *Provider[job.Backend],
) (*JobDispatcherLifecycle, *Provider[*job.Dispatcher]) {
	dispatcher := &Provider[*job.Dispatcher]{}

	return &JobDispatcherLifecycle{
		log:        log,
		backend:    backend,
		dispatcher: dispatcher,
	}, dispatcher
}

func (c *JobDispatcherLifecycle) Start(
	ctx context.Context,
	_ *koanf.Koanf,
) error {
	dispatcher := job.NewDispatcher(c.log.Get(), c.backend.Get())

	err := job.RegisterJobHandler(
		ctx,
		dispatcher,
		job.PingJobHandler,
	)
	if err != nil {
		return err
	}

	err = dispatcher.Enqueue(
		ctx,
		job.NewPingJob(),
		job.EnqueueOptions{},
	)
	if err != nil {
		return err
	}

	c.dispatcher.Set(dispatcher)

	return nil
}
