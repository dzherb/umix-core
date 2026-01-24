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

	// start with a default logger, then upgrade it
	log := logger.NewDefault()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	instanceLifecycle, instanceProvider := NewInstance()
	logLifecycle, logProvider := NewLog(log)
	dbLifecycle, dbProvider := NewDB(logProvider)
	driveLifecycle, driveProvider := NewDrive(logProvider, dbProvider)

	jobBackendLifecycle, jobExecutorLifecycle, JobBackendProvider :=
		NewWorkerPoolJobBackend(
			logProvider,
		)
	jobDispatcherLifecycle, _ := NewJobDispatcher(
		logProvider,
		JobBackendProvider,
	)

	serverLifecycle := NewServer(
		instanceProvider,
		logProvider,
		dbProvider,
		driveProvider,
	)

	app := New(log)

	app.RegisterStartQueue(
		instanceLifecycle,
		logLifecycle,
		dbLifecycle,
		driveLifecycle,
		jobBackendLifecycle,
		jobDispatcherLifecycle,
		// for now handle all the jobs within the same instance
		jobExecutorLifecycle,
		serverLifecycle,
	)

	app.RegisterStopQueue(
		serverLifecycle,
		jobBackendLifecycle,
		dbLifecycle,
	)

	return app.Run(ctx, cfg)
}
