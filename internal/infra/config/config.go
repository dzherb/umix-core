package config

import (
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/knadh/koanf/v2"
)

func Watch(
	log *slog.Logger,
	cfgPath string,
) (<-chan *koanf.Koanf, func(), error) {
	sources := []*Source{
		// order matters, keys can be overridden
		DefaultsSource(),
		FileSource(log, cfgPath),
		EnvSource(),
	}

	sources = slices.DeleteFunc(sources, func(s *Source) bool {
		return s == nil
	})

	return WatchFromSources(log, sources...)
}

func WatchFromSources( //nolint:funlen,gocognit
	log *slog.Logger,
	sources ...*Source,
) (<-chan *koanf.Koanf, func(), error) {
	k, err := loadKoanf(sources...)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"error loading config from sources: %w",
			err,
		)
	}

	cfgUpdates := make(chan *koanf.Koanf, 1)
	done := make(chan struct{})

	cfgUpdates <- k

	onSourceUpdate := func() {
		newK, err := loadKoanf(sources...)
		if err != nil {
			log.Error(
				"error reloading config from sources",
				slog.String("error", err.Error()),
			)

			return
		}

		if !newK.Bool("meta.watch_for_config_updates") {
			return
		}

		select {
		case cfgUpdates <- newK:
		case <-done:
		}
	}

	for i, s := range sources {
		err = s.Subscribe(onSourceUpdate)
		if err == nil {
			continue
		}

		for _, unsubS := range sources[:i] {
			_ = unsubS.Unsubscribe()
		}

		return nil, nil, fmt.Errorf(
			"error subscribing to %s config source: %w",
			s.Name,
			err,
		)
	}

	once := &sync.Once{}

	cancelFn := func() {
		once.Do(func() {
			close(done)
			close(cfgUpdates)

			for _, s := range sources {
				err = s.Unsubscribe()
				if err != nil {
					log.Error(
						"error unsubscribing from config source",
						slog.String("error", err.Error()),
						slog.String("source_name", s.Name),
					)
				}
			}
		})
	}

	return cfgUpdates, cancelFn, nil
}

func loadKoanf(sources ...*Source) (*koanf.Koanf, error) {
	var k = koanf.New(KeysDelimiter)

	for _, s := range sources {
		if err := k.Load(s.Provider, s.Parser); err != nil {
			return nil, fmt.Errorf("%s source: %w", s.Name, err)
		}
	}

	return k, nil
}
