package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/knadh/koanf/v2"

	minioInfra "umix/internal/infra/minio"
	postgresInfra "umix/internal/infra/postgres"
	"umix/internal/job"
	"umix/internal/logger"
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

const (
	InstanceDependencyKey   DependencyKey = "instance"
	LogDependencyKey        DependencyKey = "log"
	DBDependencyKey         DependencyKey = "db"
	DriveDependencyKey      DependencyKey = "drive"
	WorkerPoolJobBackendKey DependencyKey = "worker_pool"
	JobDispatcherKey        DependencyKey = "job_dispatcher"
)

type InstanceComponent struct {
	di *Container
}

func NewInstance(di *Container) *InstanceComponent {
	return &InstanceComponent{
		di: di,
	}
}

func (c *InstanceComponent) Start(ctx context.Context, _ *koanf.Koanf) error {
	StoreDependency(c.di, InstanceDependencyKey, Instance(ctx))

	return nil
}

type LogComponent struct {
	di *Container
}

func NewLog(di *Container) *LogComponent {
	return &LogComponent{
		di: di,
	}
}

func (c *LogComponent) Start(_ context.Context, cfg *koanf.Koanf) error {
	opt, err := loggerOptions(cfg)
	if err != nil {
		return err
	}

	h := slog.NewJSONHandler(
		os.Stdout,
		&slog.HandlerOptions{
			AddSource: true,
			Level:     opt.Level,
		},
	)

	log := slog.New(logger.NewTraceContextHandler(h))

	StoreDependency(c.di, LogDependencyKey, log)

	return nil
}

type DBComponent struct {
	di *Container

	db  *pgxpool.Pool
	log *slog.Logger
}

func NewDB(di *Container) *DBComponent {
	return &DBComponent{
		di: di,
	}
}

func (c *DBComponent) Start(ctx context.Context, cfg *koanf.Koanf) error {
	lvl, err := postgresTraceLevel(cfg)
	if err != nil {
		return err
	}

	pgCfg, err := postgresConfig(cfg)
	if err != nil {
		return err
	}

	c.log = MustGetDependency[*slog.Logger](c.di, LogDependencyKey)

	tracer := postgresInfra.NewQueryTracer(c.log, lvl)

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

	c.db = pool

	StoreDependency(c.di, DBDependencyKey, pool)

	return nil
}

func (c *DBComponent) Stop(ctx context.Context) error {
	if c.db != nil {
		c.log.DebugContext(ctx, "closing postgres connection pool")
		c.db.Close()
	}

	return nil
}

type ServerComponent struct {
	di *Container

	log    *slog.Logger
	server *rest.Server
}

func NewServer(di *Container) *ServerComponent {
	return &ServerComponent{di: di}
}

func (c *ServerComponent) Start(ctx context.Context, cfg *koanf.Koanf) error {
	serverCfg, err := serverConfig(cfg)
	if err != nil {
		return err
	}

	c.log = MustGetDependency[*slog.Logger](c.di, LogDependencyKey)
	instance := MustGetDependency[string](c.di, InstanceDependencyKey)
	driveService := MustGetDependency[*drive.Drive](c.di, DriveDependencyKey)

	h := rest.RootHandler(
		c.log,
		handler.NewAPIHandler(
			handler.NewPingHandler(instance),
			handler.NewMediaHandler(c.log, driveService),
		),
		apiConfig(cfg),
	)

	server := rest.NewServer(c.log, h, serverCfg)

	c.server = server

	go func() {
		c.log.Info(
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

func (c *ServerComponent) Stop(ctx context.Context) error {
	if c.server != nil {
		c.log.DebugContext(ctx, "shutting down http server")

		return c.server.Shutdown(ctx)
	}

	return nil
}

type DriveComponent struct {
	di *Container
}

func NewDrive(di *Container) *DriveComponent {
	return &DriveComponent{di: di}
}

func (c *DriveComponent) Start(ctx context.Context, cfg *koanf.Koanf) error {
	s3Cfg, err := s3Config(cfg)
	if err != nil {
		return err
	}

	log := MustGetDependency[*slog.Logger](c.di, LogDependencyKey)
	db := MustGetDependency[*pgxpool.Pool](c.di, DBDependencyKey)

	minioClient, err := minioInfra.NewMinioClient(
		ctx,
		log,
		s3Cfg,
	)
	if err != nil {
		return err
	}

	StoreDependency(
		c.di,
		DriveDependencyKey,
		drive.New(
			log,
			drive.NewS3Client(minioClient),
			db,
			repository.NewMediaFilesRepository(db),
		),
	)

	return nil
}

type WorkerPoolJobBackendComponent struct {
	di *Container
}

type WorkerPoolJobExecutorComponent struct {
	di *Container

	log     *slog.Logger
	backend *job.WorkerPoolBackend
}

func NewWorkerPoolJobBackend(di *Container) (
	*WorkerPoolJobBackendComponent,
	*WorkerPoolJobExecutorComponent,
) {
	backendComponent := &WorkerPoolJobBackendComponent{
		di: di,
	}

	jobExecutorComponent := &WorkerPoolJobExecutorComponent{
		di: di,
	}

	return backendComponent, jobExecutorComponent
}

func (c *WorkerPoolJobBackendComponent) Start(
	_ context.Context,
	_ *koanf.Koanf,
) error {
	const (
		workers   = 10
		queueSize = 500
	)

	log := MustGetDependency[*slog.Logger](c.di, LogDependencyKey)

	backend := job.NewWorkerPoolBackend(log, workers, queueSize)

	StoreDependency(c.di, WorkerPoolJobBackendKey, backend)

	return nil
}

func (c *WorkerPoolJobExecutorComponent) Start(
	_ context.Context,
	_ *koanf.Koanf,
) error {
	c.log = MustGetDependency[*slog.Logger](c.di, LogDependencyKey)
	c.backend = MustGetDependency[*job.WorkerPoolBackend](
		c.di,
		WorkerPoolJobBackendKey,
	)

	c.backend.Start()

	return nil
}

func (c *WorkerPoolJobExecutorComponent) Stop(ctx context.Context) error {
	if c.backend != nil {
		c.log.DebugContext(ctx, "shutting down worker pool job backend")
		c.backend.Stop(ctx)
	}

	return nil
}

type JobDispatcherComponent struct {
	di *Container
}

func NewJobDispatcher(di *Container) *JobDispatcherComponent {
	return &JobDispatcherComponent{
		di: di,
	}
}

func (c *JobDispatcherComponent) Start(
	ctx context.Context,
	_ *koanf.Koanf,
) error {
	log := MustGetDependency[*slog.Logger](c.di, LogDependencyKey)
	backend := MustGetDependency[*job.WorkerPoolBackend](
		c.di,
		WorkerPoolJobBackendKey,
	)

	dispatcher := job.NewDispatcher(log, backend)

	err := job.RegisterJobHandler(
		ctx,
		dispatcher,
		job.NewPingJobHandler(log),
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

	StoreDependency(c.di, JobDispatcherKey, dispatcher)

	return nil
}
