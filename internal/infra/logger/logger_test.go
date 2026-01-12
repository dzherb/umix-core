package logger_test

import (
	"bufio"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"umix/internal/infra/logger"
)

type LoggerTestSuite struct {
	suite.Suite

	realStdout *os.File

	CapturedStdout io.Reader
}

var _ suite.SetupTestSuite = new(LoggerTestSuite)
var _ suite.TearDownTestSuite = new(LoggerTestSuite)

func (l *LoggerTestSuite) SetupTest() {
	l.realStdout = os.Stdout

	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}

	os.Stdout = w
	l.CapturedStdout = r
}

func (l *LoggerTestSuite) TearDownTest() {
	_ = os.Stdout.Close()
	os.Stdout = l.realStdout
}

func (l *LoggerTestSuite) TestApplyOptions() {
	scan := bufio.NewScanner(l.CapturedStdout)

	log := logger.New(logger.Options{Level: slog.LevelInfo})

	log.Debug("debug msg")
	log.Info("info msg")
	derivedLog := log.With("key1", "value1")
	derivedLog.Info("info msg from derived")

	l.Require().True(scan.Scan())
	l.Contains(scan.Text(), "info msg")
	l.Require().True(scan.Scan())
	l.Contains(scan.Text(), "info msg from derived")

	logger.ApplyOptions(log, logger.Options{Level: slog.LevelError})

	log.Info("info msg2")
	log.Error("error msg")
	derivedLog.Info("info msg2 from derived")
	derivedLog.Error("error msg from derived")

	l.Require().True(scan.Scan())
	l.Contains(scan.Text(), "error msg")
	l.Require().True(scan.Scan())
	l.Contains(scan.Text(), "error msg from derived")
}

func TestLoggerTestSuite(t *testing.T) { //nolint:paralleltest
	suite.Run(t, new(LoggerTestSuite))
}
