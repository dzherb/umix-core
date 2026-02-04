package app

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/tracelog"
	"github.com/knadh/koanf/v2"

	"umix/internal/infra/logger"
	"umix/internal/infra/minio"
	"umix/internal/infra/postgres"
	"umix/internal/infra/valkey"
	"umix/internal/service/auth"
	"umix/internal/transport/rest"
	"umix/pkg/secret"
)

var ErrConfigParsing = fmt.Errorf("error parsing config")

func asConfigParseError(err error) error {
	return fmt.Errorf("%w: %w", ErrConfigParsing, err)
}

func valueRequiredError(key string) error {
	return asConfigParseError(
		fmt.Errorf("'%s' value is required", key),
	)
}

func valueNotValidError(key string, reason string) error {
	if reason == "" {
		return asConfigParseError(
			fmt.Errorf("'%s' value is not valid", key),
		)
	}

	return asConfigParseError(
		fmt.Errorf("'%s' value is not valid: %s", key, reason),
	)
}

func appConfig(k *koanf.Koanf) (Config, error) {
	const (
		instanceKey        = "app.instance"
		startupTimeoutKey  = "app.startup_timeout"
		shutdownTimeoutKey = "app.shutdown_timeout"
	)

	cfg := Config{
		Instance:        k.String(instanceKey),
		StartupTimeout:  k.Duration(startupTimeoutKey),
		ShutdownTimeout: k.Duration(shutdownTimeoutKey),
	}

	if cfg.Instance == "" {
		return cfg, valueRequiredError(instanceKey)
	}

	return cfg, nil
}

func loggerOptions(k *koanf.Koanf) (logger.Options, error) {
	const lvlKey = "logger.level"

	var opt logger.Options

	var logLvl slog.Level

	err := logLvl.UnmarshalText([]byte(k.String(lvlKey)))
	if err != nil {
		return opt, valueNotValidError(lvlKey, err.Error())
	}

	opt.Level = logLvl

	return opt, nil
}

func serverConfig(k *koanf.Koanf) (rest.ServerConfig, error) {
	const (
		hostKey              = "web_server.host"
		portKey              = "web_server.port"
		readHeaderTimeoutKey = "web_server.read_header_timeout"
	)

	var cfg rest.ServerConfig

	cfg.Host = k.String(hostKey)
	if cfg.Host == "" {
		return cfg, valueRequiredError(hostKey)
	}

	cfg.Port = k.Int(portKey)
	if cfg.Port == 0 {
		return cfg, valueRequiredError(portKey)
	}

	cfg.ReadHeaderTimeout = k.Duration(readHeaderTimeoutKey)

	return cfg, nil
}

func apiConfig(k *koanf.Koanf) rest.APIConfig {
	const (
		responseTimeoutKey           = "web_server.api.response_timeout"
		debugLogProcessedRequestsKey = "web_server.api.debug_log_processed_requests"
	)

	return rest.APIConfig{
		ResponseTimeout:           k.Duration(responseTimeoutKey),
		DebugLogProcessedRequests: k.Bool(debugLogProcessedRequestsKey),
	}
}

func postgresTraceLevel(k *koanf.Koanf) (tracelog.LogLevel, error) {
	const lvlKey = "database.postgres.trace_level"

	traceLvl, err := tracelog.LogLevelFromString(
		k.String(lvlKey),
	)
	if err != nil {
		return 0, valueNotValidError(lvlKey, err.Error())
	}

	return traceLvl, nil
}

func postgresConfig(k *koanf.Koanf) (postgres.Config, error) {
	const (
		dsnKey              = "database.postgres.dsn"
		statementTimeoutKey = "database.postgres.statement_timeout"
	)

	var cfg postgres.Config

	cfg.DSN = k.String(dsnKey)
	if cfg.DSN == "" {
		return cfg, valueRequiredError(dsnKey)
	}

	cfg.StatementTimeout = k.Duration(statementTimeoutKey)

	return cfg, nil
}

func valkeyConfig(k *koanf.Koanf) (valkey.Config, error) {
	const (
		dsnKey = "valkey.dsn"
	)

	var cfg valkey.Config

	cfg.DSN = k.String(dsnKey)
	if cfg.DSN == "" {
		return cfg, valueRequiredError(dsnKey)
	}

	return cfg, nil
}

func s3Config(k *koanf.Koanf) (minio.Config, error) {
	const (
		endpointKey = "s3_storage.endpoint"
		accessKey   = "s3_storage.access_key"
		secretKey   = "s3_storage.secret_key" //nolint:gosec
		useSSL      = "s3_storage.use_ssl"
	)

	var cfg minio.Config

	cfg.Endpoint = k.String(endpointKey)
	if cfg.Endpoint == "" {
		return cfg, valueRequiredError(endpointKey)
	}

	accessK := k.String(accessKey)
	if accessK == "" {
		return cfg, valueRequiredError(accessKey)
	}

	secretK := k.String(secretKey)
	if secretK == "" {
		return cfg, valueRequiredError(secretKey)
	}

	cfg.AccessKey = secret.New(accessK)
	cfg.SecretKey = secret.New(accessK)
	cfg.UseSSL = k.Bool(useSSL)

	return cfg, nil
}

func authConfig(k *koanf.Koanf) (auth.Config, error) {
	const (
		accessTokenSecret  = "authentication.access_token_secret"
		refreshTokenSecret = "authentication.refresh_token_secret"
	)

	var cfg auth.Config

	accessSecret := k.String(accessTokenSecret)
	if accessSecret == "" {
		return cfg, valueRequiredError(accessTokenSecret)
	}

	refreshSecret := k.String(refreshTokenSecret)
	if refreshSecret == "" {
		return cfg, valueRequiredError(refreshTokenSecret)
	}

	cfg.AccessTokenSecret = secret.New(accessSecret)
	cfg.RefreshTokenSecret = secret.New(refreshSecret)

	return cfg, nil
}
