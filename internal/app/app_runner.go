package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"umix/internal/infra/config"
	"umix/internal/infra/logger"
)

func Run(cfgPath string) error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	di := NewContainer()

	// Start with a default logger, then upgrade it.
	log := logger.NewDefault()
	StoreDependency(di, LogDependencyKey, log)

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	instanceComponent := NewInstance(di)
	logComponent := NewLog(di)
	dbComponent := NewDB(di)
	driveComponent := NewDrive(di)
	jobBackendComponent, jobExecutorComponent := NewWorkerPoolJobBackend(di)
	jobDispatcherComponent := NewJobDispatcher(di)
	serverComponent := NewServer(di)

	app := New(log)

	app.RegisterStartQueue(
		instanceComponent,
		logComponent,
		dbComponent,
		driveComponent,
		jobBackendComponent,
		jobDispatcherComponent,
		// For now handle all jobs within the same instance.
		jobExecutorComponent,
		serverComponent,
	)

	// Gracefully stop the app by stopping the specified components one by one.
	// shutdown_timeout can be set to force stop the app after N second.
	app.RegisterStopQueue(
		// Stop accepting new connections and wait for existing to finish.
		serverComponent,
		// Then stop accepting new jobs and wait for existing to finish.
		jobExecutorComponent,
		// Then stop accepting new db requests and wait for existing to finish.
		dbComponent,
	)

	return app.Run(ctx, cfg)
}
