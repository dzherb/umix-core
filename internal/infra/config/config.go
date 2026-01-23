package config

import (
	"fmt"
	"slices"

	"github.com/knadh/koanf/v2"
)

func Load(cfgPath string) (*koanf.Koanf, error) {
	sources := []*Source{
		// order matters, keys can be overridden
		DefaultsSource(),
		FileSource(cfgPath),
		EnvSource(),
	}

	sources = slices.DeleteFunc(sources, func(s *Source) bool {
		return s == nil
	})

	return LoadFromSources(sources...)
}

func LoadFromSources(sources ...*Source) (*koanf.Koanf, error) {
	var k = koanf.New(KeysDelimiter)

	for _, s := range sources {
		if err := k.Load(s.Provider, s.Parser); err != nil {
			return nil, fmt.Errorf(
				"error loading config from source %s: %w",
				s.Name,
				err,
			)
		}
	}

	return k, nil
}
