package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"umix/internal/infra/config"
)

func Run(cfgPaths []string) error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	di := NewContainer()

	cfg, err := config.Load(cfgPaths)
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	logComponent := NewLog(di)
	// Logger is used internally by the app runner,
	// so initiate it manually first...
	_ = logComponent.Start(context.TODO(), cfg)

	instanceComponent := NewInstance(di)
	valkeyComponent := NewValkey(di)
	dbComponent := NewDB(di)
	jobBackendComponent, jobExecutorComponent := NewWorkerPoolJobBackend(di)
	jobDispatcherComponent := NewJobDispatcher(di)
	authServiceComponent := NewAuthService(di)
	driveServiceComponent := NewDriveService(di)
	cronScheduler := NewCronScheduler(di)
	serverComponent := NewServer(di)

	app := New(LogDependency.MustGet(di))

	app.RegisterStartQueue(
		instanceComponent,
		valkeyComponent,
		dbComponent,
		jobBackendComponent,
		jobDispatcherComponent,
		authServiceComponent,
		driveServiceComponent,
		// For now, handle all the jobs within the same instance.
		jobExecutorComponent,
		cronScheduler,
		serverComponent,
	)

	// Gracefully stop the app by stopping the specified components one by one.
	// shutdown_timeout can be set to force stop the app after N second.
	app.RegisterStopQueue(
		// Stop accepting new http connections and wait for the existing to finish.
		serverComponent,
		// Then stop dispatching new cron jobs.
		cronScheduler,
		// Then stop handling new jobs and wait for the existing to finish.
		jobExecutorComponent,
		// Then stop accepting new db requests and wait for the existing to finish.
		dbComponent,
		// Finally, close the cache.
		valkeyComponent,
	)

	return app.Run(ctx, cfg)
}
