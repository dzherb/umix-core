package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/knadh/koanf/v2"
	"github.com/netresearch/go-cron"
	"github.com/valkey-io/valkey-go"

	minioInfra "umix/internal/infra/minio"
	postgresInfra "umix/internal/infra/postgres"
	valkeyInfra "umix/internal/infra/valkey"
	"umix/internal/job"
	jobHandler "umix/internal/job/handler"
	"umix/internal/job/jobdef"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/scheduler"
	"umix/internal/service/auth"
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

var (
	InstanceDependency      = DefineDependency[string]("instance")
	LogDependency           = DefineDependency[*slog.Logger]("log")
	DBDependency            = DefineDependency[*pgxpool.Pool]("db")
	ValkeyDependency        = DefineDependency[valkey.Client]("valkey")
	DriveServiceDependency  = DefineDependency[*drive.Drive]("drive")
	AuthServiceDependency   = DefineDependency[*auth.Auth]("auth")
	CleanerDependency       = DefineDependency[*drive.Cleaner]("cleaner")
	WorkerPoolDependency    = DefineDependency[*job.WorkerPoolBackend]("wp")
	JobDispatcherDependency = DefineDependency[*job.Dispatcher]("dispatcher")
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
	InstanceDependency.Set(c.di, Instance(ctx))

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

	LogDependency.Set(c.di, log)

	return nil
}

type DBComponent struct {
	di *Container

	pool *pgxpool.Pool
	log  *slog.Logger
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

	c.log = LogDependency.MustGet(c.di)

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

	c.pool = pool

	DBDependency.Set(c.di, pool)

	return nil
}

func (c *DBComponent) Stop(ctx context.Context) error {
	if c.pool != nil {
		c.log.DebugContext(ctx, "closing postgres connection pool")
		c.pool.Close()
	}

	return nil
}

type ValkeyComponent struct {
	di *Container

	log    *slog.Logger
	client valkey.Client
}

func NewValkey(di *Container) *ValkeyComponent {
	return &ValkeyComponent{
		di: di,
	}
}

func (c *ValkeyComponent) Start(ctx context.Context, cfg *koanf.Koanf) error {
	valkeyCfg, err := valkeyConfig(cfg)
	if err != nil {
		return err
	}

	client, err := valkeyInfra.NewClient(valkeyCfg)
	if err != nil {
		return err
	}

	err = client.Do(ctx, client.B().Ping().Build()).Error()
	if err != nil {
		return fmt.Errorf("ping valkey: %w", err)
	}

	c.log = LogDependency.MustGet(c.di)
	c.log.DebugContext(ctx, "valkey ping is successful")

	c.client = client

	ValkeyDependency.Set(c.di, client)

	return nil
}

func (c *ValkeyComponent) Stop(ctx context.Context) error {
	if c.client != nil {
		c.log.DebugContext(ctx, "closing valkey connection")
		c.client.Close()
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

	c.log = LogDependency.MustGet(c.di)
	instance := InstanceDependency.MustGet(c.di)
	driveService := DriveServiceDependency.MustGet(c.di)
	authService := AuthServiceDependency.MustGet(c.di)

	h := rest.RootHandler(
		c.log,
		handler.NewAPIHandler(
			handler.NewPingHandler(instance),
			handler.NewAuthHandler(
				c.log,
				authService,
				[]netip.Prefix{},
			),
			handler.NewMediaHandler(c.log, driveService),
			handler.NewReleasePagesHandler(),
		),
		authService,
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

type DriveServiceComponent struct {
	di *Container
}

func NewDriveService(di *Container) *DriveServiceComponent {
	return &DriveServiceComponent{di: di}
}

func (c *DriveServiceComponent) Start(
	ctx context.Context,
	cfg *koanf.Koanf,
) error {
	s3Cfg, err := s3Config(cfg)
	if err != nil {
		return err
	}

	log := LogDependency.MustGet(c.di)
	db := DBDependency.MustGet(c.di)
	dispatcher := JobDispatcherDependency.MustGet(c.di)

	minioClient, err := minioInfra.NewMinioClient(
		ctx,
		log,
		s3Cfg,
	)
	if err != nil {
		return err
	}

	s3Client := drive.NewS3Client(minioClient)
	mediaRepo := repository.NewMediaFilesRepository(db)

	DriveServiceDependency.Set(
		c.di,
		drive.New(
			log,
			s3Client,
			db,
			mediaRepo,
			dispatcher,
		),
	)

	CleanerDependency.Set(
		c.di,
		drive.NewCleaner(log, mediaRepo, s3Client),
	)

	return nil
}

type AuthServiceComponent struct {
	di *Container
}

func NewAuthService(di *Container) *AuthServiceComponent {
	return &AuthServiceComponent{di: di}
}

func (c *AuthServiceComponent) Start(
	_ context.Context,
	cfg *koanf.Koanf,
) error {
	authCfg, err := authConfig(cfg)
	if err != nil {
		return err
	}

	db := DBDependency.MustGet(c.di)
	log := LogDependency.MustGet(c.di)

	usersRepo := repository.NewUsersRepository(db)
	sessionsRepo := repository.NewAuthSessionsRepository(db)

	authService := auth.New(
		log,
		db,
		usersRepo,
		sessionsRepo,
		authCfg,
	)

	AuthServiceDependency.Set(c.di, authService)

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

	log := LogDependency.MustGet(c.di)

	backend := job.NewWorkerPoolBackend(log, workers, queueSize)

	WorkerPoolDependency.Set(c.di, backend)

	return nil
}

func (c *WorkerPoolJobExecutorComponent) Start(
	ctx context.Context,
	_ *koanf.Koanf,
) error {
	c.log = LogDependency.MustGet(c.di)
	c.backend = WorkerPoolDependency.MustGet(c.di)

	err := job.RegisterHandler(
		ctx,
		c.log,
		c.backend,
		jobHandler.NewPingHandler(c.log),
	)
	if err != nil {
		return err
	}

	err = job.RegisterHandler(
		ctx,
		c.log,
		c.backend,
		jobHandler.NewCheckMediaFileHandler(),
	)
	if err != nil {
		return err
	}

	err = job.RegisterHandler(
		ctx,
		c.log,
		c.backend,
		jobHandler.NewCleanupExpiredUploadsHandler(
			CleanerDependency.MustGet(c.di),
		),
	)
	if err != nil {
		return err
	}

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
	_ context.Context,
	_ *koanf.Koanf,
) error {
	log := LogDependency.MustGet(c.di)
	backend := WorkerPoolDependency.MustGet(c.di)

	dispatcher := job.NewDispatcher(log, backend)

	JobDispatcherDependency.Set(c.di, dispatcher)

	return nil
}

type CronSchedulerComponent struct {
	di *Container

	log       *slog.Logger
	scheduler *scheduler.CronScheduler
}

func NewCronScheduler(di *Container) *CronSchedulerComponent {
	return &CronSchedulerComponent{
		di: di,
	}
}

func (c *CronSchedulerComponent) Start(
	ctx context.Context,
	_ *koanf.Koanf,
) error {
	c.log = LogDependency.MustGet(c.di)
	jobDispatcher := JobDispatcherDependency.MustGet(c.di)
	valkeyClient := ValkeyDependency.MustGet(c.di)

	schedulesRepo := repository.NewJobSchedulesRepository(valkeyClient)
	cronEngine := cron.New()

	c.scheduler = scheduler.NewCronScheduler(
		c.log,
		cronEngine,
		jobDispatcher,
		schedulesRepo,
	)

	err := c.scheduler.Schedule(
		ctx,
		"*/3 * * * *",
		&jobdef.Ping{OK: true},
		scheduler.CronScheduleOptions{},
	)
	if err != nil {
		return err
	}

	err = c.scheduler.Schedule(
		ctx,
		"30 * * * *",
		&jobdef.CleanupExpiredUploads{},
		scheduler.CronScheduleOptions{},
	)
	if err != nil {
		return err
	}

	c.scheduler.Start()

	return nil
}

func (c *CronSchedulerComponent) Stop(ctx context.Context) error {
	if c.scheduler != nil {
		c.log.DebugContext(ctx, "shutting down cron scheduler")
		c.scheduler.Stop(ctx)
	}

	return nil
}
