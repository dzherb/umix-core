package middleware_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"umix/internal/logger"
	"umix/internal/testkit"
	"umix/internal/transport/rest/middleware"
)

func TestLoggerWithTraceIDCtx(t *testing.T) {
	t.Parallel()

	h := testkit.NewSlogHandler()
	log := slog.New(h)

	calls := 0

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		traceID := logger.TraceIDFromCtx(ctx)
		logFromCtx := logger.FromContext(ctx, logger.Noop)

		logFromCtx.Info("hello test")

		traceIDKeysCount := 0

		h.Records()[calls].Attrs(func(attr slog.Attr) bool {
			if attr.Key == logger.TraceIDLogKey {
				assert.Equal(t, traceID.String(), attr.Value.String())

				traceIDKeysCount++
			}

			return true
		})

		assert.NotEqual(t, "", traceID)
		assert.Equal(t, h.Records()[calls].Message, "hello test")
		assert.Equal(t, 1, traceIDKeysCount)

		calls++
	})

	wrappedHandler := middleware.LoggerWithTraceIDCtx(log)(handler)

	wrappedHandler.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/resource1", nil),
	)

	wrappedHandler.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/resource2", nil),
	)

	assert.Equal(t, 2, calls)
}
