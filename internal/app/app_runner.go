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

	cfgUpdates, cancel, err := config.Watch(log, cfgPath)
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	defer cancel()

	instanceLifecycle, instanceProvider := NewInstance()
	logLifecycle, logProvider := NewLog(log)
	dbLifecycle, dbProvider := NewDB(logProvider)
	serverLifecycle := NewServer(
		instanceProvider,
		logProvider,
		dbProvider,
	)

	app := New(log)

	app.RegisterStartQueue(
		instanceLifecycle,
		logLifecycle,
		dbLifecycle,
		serverLifecycle,
	)

	app.RegisterStopQueue(
		serverLifecycle,
		dbLifecycle,
	)

	return app.Run(ctx, cfgUpdates)
}
