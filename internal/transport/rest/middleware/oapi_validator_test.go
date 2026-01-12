package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/middleware"
)

func TestOAPIValidator(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	cases := []struct {
		method            string
		path              string
		expectedStatus    int
		expectedToContain string
	}{
		{
			method:            http.MethodGet,
			path:              "/nonexistent",
			expectedStatus:    http.StatusNotFound,
			expectedToContain: string(api.ResourceDoesNotExistErrorType),
		},
		{
			method:            http.MethodPost,
			path:              "/ping",
			expectedStatus:    http.StatusMethodNotAllowed,
			expectedToContain: string(api.MethodNotAllowedErrorType),
		},
		// should also add cases for 401 and 422,
		// but currently the spec is too simple
		{
			method:            http.MethodGet,
			path:              "/ping",
			expectedStatus:    http.StatusOK,
			expectedToContain: "all ok",
		},
	}

	for _, c := range cases {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			r := httptest.NewRequest(c.method, c.path, nil)

			h := middleware.OAPIValidator(spec)(
				http.HandlerFunc(
					func(w http.ResponseWriter, r *http.Request) {
						_, _ = w.Write([]byte("all ok"))
					},
				),
			)

			h.ServeHTTP(w, r)

			assert.Equal(t, c.expectedStatus, w.Code)
			assert.Contains(t, w.Body.String(), c.expectedToContain)
		})
	}
}
