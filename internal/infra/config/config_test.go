package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/knadh/koanf/maps"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/infra/config"
	"umix/internal/logger"
)

func TestSourcesPriority(t *testing.T) {
	t.Parallel()

	testCfg := map[string]any{
		"meta.watch_for_config_updates": true,
		"logger.level":                  "error",
		"database.postgres.dsn":         "postgres://postgres:pswd@host:5432/test",
		"database.postgres.trace_level": "debug",
	}

	s1 := &config.Source{
		Name:     "test_source1",
		Provider: confmap.Provider(testCfg, config.KeysDelimiter),
	}

	s2 := &config.Source{
		Name: "test_source1",
		Provider: confmap.Provider(
			map[string]any{
				"logger.level":                  "debug",
				"database.postgres.trace_level": "none",
			},
			config.KeysDelimiter,
		),
	}

	s3 := &config.Source{
		Name: "test_source1",
		Provider: confmap.Provider(
			map[string]any{
				"logger.level": "warn",
			},
			config.KeysDelimiter,
		),
	}

	cfgUpdates, cancel, err := config.WatchFromSources(logger.Noop, s1, s2, s3)

	require.NoError(t, err)

	defer cancel()

	cfg := <-cfgUpdates

	assert.Equal(
		t,
		testCfg["database.postgres.dsn"],
		cfg.Get("database.postgres.dsn"),
	)
	assert.Equal(
		t,
		"none",
		cfg.Get("database.postgres.trace_level"),
	)
	assert.Equal(t, "warn", cfg.Get("logger.level"))
}

func TestEnvSource(t *testing.T) { //nolint:paralleltest
	kv := map[string]string{
		config.EnvPrefix + "SIMPLE_KEY":        "4",
		config.EnvPrefix + "PARENT__CHILD_KEY": "8",
		config.EnvPrefix + "SLICE":             "15 16 23",
		"NOT_PREFIXED":                         "42",
	}

	for k, v := range kv {
		t.Setenv(k, v)
	}

	res, err := config.EnvSource().Provider.Read()
	require.NoError(t, err)

	res, _ = maps.Flatten(res, nil, config.KeysDelimiter)

	assert.Equal(t, "4", res["simple_key"])
	assert.Equal(t, "8", res["parent.child_key"])
	assert.Equal(t, []string{"15", "16", "23"}, res["slice"])
	assert.Nil(t, res["not_prefixed"])
}

func clearFile(t *testing.T, file *os.File) {
	t.Helper()

	require.NoError(t, file.Truncate(0))
	_, err := file.Seek(0, 0)
	require.NoError(t, err)
}

func TestConfigFileWatching(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	fPath := filepath.Join(tmpDir, "config.yaml")
	file, err := os.Create(fPath) //nolint:gosec
	require.NoError(t, err)

	defer func(file *os.File) {
		assert.NoError(t, file.Close())
	}(file)

	_, err = file.WriteString(`{
		"meta": {
			"watch_for_config_updates": true
		},
		"logger": {
			"level": "debug"
		}
	}`)

	require.NoError(t, err)

	cfgUpdates, cancel, err := config.WatchFromSources(
		logger.Noop,
		config.FileSource(logger.Noop, fPath),
	)

	require.NoError(t, err)

	defer cancel()

	cfg := <-cfgUpdates

	assert.Equal(t, "debug", cfg.Get("logger.level"))

	clearFile(t, file)
	_, err = file.WriteString(`{
		"meta": {
			"watch_for_config_updates": true
		},
		"logger": {
			"level": "warn"
		}
	}`)

	require.NoError(t, err)

	cfg = <-cfgUpdates

	assert.Equal(t, "warn", cfg.Get("logger.level"))

	cancel()

	clearFile(t, file)
	_, err = file.WriteString(`{
		"meta": {
			"watch_for_config_updates": true
		},
		"logger": {
			"level": "error"
		}
	}`)

	require.NoError(t, err)

	select {
	case _, ok := <-cfgUpdates:
		if ok {
			assert.FailNow(t, "should not get any updates after cancel call")
		}
	case <-time.After(100 * time.Millisecond):
	}
}
