package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"umix/internal/transport/rest/api"
)

func TestWriteErrorResponse(t *testing.T) {
	t.Parallel()

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	api.WriteErrorResponse(
		w, r,
		api.NewErrorResponse(
			http.StatusBadRequest,
			"ERR_BAD_REQUEST",
			"Bad request",
		),
	)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(
		t,
		`{"error":{"type":"ERR_BAD_REQUEST","status_code":400,"message":"Bad request"}}`,
		w.Body.String(),
	)
}
