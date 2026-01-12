package api_test

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"umix/internal/logger"
	"umix/internal/testkit"
	"umix/internal/transport/rest/api"
)

func TestWriteError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		Err            error
		ExpectedStatus int
		ExpectedBody   string
	}{
		{
			api.NewError(
				http.StatusBadRequest,
				"ERR_BAD_REQUEST",
				"Bad request",
			),
			http.StatusBadRequest,
			`{"error":{"type":"ERR_BAD_REQUEST","status_code":400,"message":"Bad request"}}`,
		},
		{
			api.NewTimeoutError("Timed out"),
			http.StatusGatewayTimeout,
			fmt.Sprintf(
				`{"error":{"type":"%s","status_code":504,"message":"Timed out"}}`,
				api.TimeoutErrorType,
			),
		},
		{
			fmt.Errorf("fmt error"),
			http.StatusInternalServerError,
			fmt.Sprintf(
				`{"error":{"type":"%s","status_code":500,"message":"%s"}}`,
				api.InternalErrorType,
				api.DefaultInternalError.ErrorBody.Message,
			),
		},
	}

	for _, c := range cases {
		t.Run(c.Err.Error(), func(t *testing.T) {
			t.Parallel()

			h := testkit.NewSlogHandler()
			log := slog.New(h)

			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/", nil)

			r = r.WithContext(logger.ContextWithLogger(r.Context(), log))

			api.WriteError(w, r, c.Err)

			assert.Equal(t, c.ExpectedStatus, w.Code)
			assert.JSONEq(t, c.ExpectedBody, w.Body.String())

			var APIError api.APIError
			if errors.As(c.Err, &APIError) {
				assert.Equal(t, 0, len(h.Records()))
				return
			}

			assert.Equal(t, slog.LevelWarn, h.Records()[0].Level)
		})
	}
}
