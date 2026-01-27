package valkey

import (
	"github.com/valkey-io/valkey-go"
)

type Config struct {
	DSN string
}

func NewClient(cfg Config) (valkey.Client, error) {
	opts := valkey.MustParseURL(cfg.DSN)

	return valkey.NewClient(opts)
}
