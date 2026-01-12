package config

import (
	"log/slog"
	"strings"

	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Source struct {
	Name     string
	Provider koanf.Provider
	Parser   koanf.Parser

	// source can be watched for changes
	SubscribeFn   func(func()) error
	UnsubscribeFn func() error
}

func (l *Source) Subscribe(cb func()) error {
	if l.SubscribeFn != nil {
		return l.SubscribeFn(cb)
	}

	return nil
}

func (l *Source) Unsubscribe() error {
	if l.UnsubscribeFn != nil {
		return l.UnsubscribeFn()
	}

	return nil
}

const KeysDelimiter = "."

var DefaultsSource = func() *Source {
	return &Source{
		Name:     "defaults",
		Provider: confmap.Provider(defaults, KeysDelimiter),
	}
}

func FileSource(log *slog.Logger, path string) *Source {
	if path == "" {
		return nil
	}

	provider := file.Provider(path)

	return &Source{
		Name:     "file",
		Provider: provider,
		Parser:   json.Parser(),
		SubscribeFn: func(updateCfg func()) error {
			return provider.Watch(func(_ any, err error) {
				if err != nil {
					log.Error("error watching config file", "error", err)
					return
				}

				log.Info("config file changed")

				updateCfg()
			})
		},
		UnsubscribeFn: provider.Unwatch,
	}
}

const EnvPrefix = "UMIX__"

var EnvSource = func() *Source {
	return &Source{
		Name: "env",
		// transform env keys from UMIX__PARENT__CHILD_KEY to parent.child_key
		Provider: env.Provider(
			KeysDelimiter,
			env.Opt{
				Prefix: EnvPrefix,
				TransformFunc: func(k, v string) (string, any) {
					k = strings.ReplaceAll(strings.ToLower(
						strings.TrimPrefix(k, EnvPrefix),
					), "__", KeysDelimiter)

					if strings.Contains(v, " ") {
						return k, strings.Split(v, " ")
					}

					return k, v
				},
			},
		),
	}
}
