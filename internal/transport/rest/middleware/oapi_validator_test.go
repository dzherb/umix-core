package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/logger"
	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/middleware"
)

func TestOAPIValidator_ValidationPasses(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(
		http.MethodGet,
		"/ping",
		nil,
	)

	h := middleware.OAPIValidator(logger.Noop, spec)(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("all ok"))
			},
		),
	)

	h.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "all ok")
}

func TestOAPIValidator_ValidationFails(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	cases := []struct {
		path              string
		method            string
		body              []byte
		expectedStatus    int
		expectedToContain string
	}{
		{
			path:              "/nonexistent",
			method:            http.MethodGet,
			expectedStatus:    http.StatusNotFound,
			expectedToContain: string(api.ResourceDoesNotExistErrorType),
		},
		{
			path:              "/ping",
			method:            http.MethodPost,
			expectedStatus:    http.StatusMethodNotAllowed,
			expectedToContain: string(api.MethodNotAllowedErrorType),
		},
		{
			path:              "/pages/releases",
			method:            http.MethodPost,
			body:              []byte(`{"wrong_field": true}`),
			expectedStatus:    http.StatusUnprocessableEntity,
			expectedToContain: string(api.ValidationFailedErrorType),
		},
	}

	for _, c := range cases {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			r := httptest.NewRequest(
				c.method,
				c.path,
				bytes.NewReader(c.body),
			)

			h := middleware.OAPIValidator(logger.Noop, spec)(
				http.HandlerFunc(
					func(w http.ResponseWriter, r *http.Request) {
						_, _ = w.Write([]byte("all ok"))
					},
				),
			)

			h.ServeHTTP(w, r)

			assert.Equal(t, c.expectedStatus, w.Code)
			assert.Contains(t, w.Body.String(), c.expectedToContain)
			assert.NotContains(t, w.Body.String(), "all ok")
		})
	}
}

var validReleasePageCreateRequest = map[string]any{
	"slug":           "example-slug",
	"cover_media_id": "12c5ac7c-32a8-4107-8816-c7d4e05f8d74",
	"artist":         "poterpevshie",
	"title":          "word",
	"links": []string{
		"http://example.com",
		"https://example2.com",
	},
}

func TestOAPIValidator_SecurityContext(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	body, err := json.Marshal(validReleasePageCreateRequest)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	// some protected endpoint
	r := httptest.NewRequest(
		http.MethodPost,
		"/pages/releases",
		bytes.NewReader(body),
	)

	r.Header.Set("Content-Type", "application/json")

	called := false

	h := middleware.OAPIValidator(logger.Noop, spec)(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				_, ok := r.Context().Value(
					middleware.BearerAuthSecurityKey,
				).([]string)

				require.True(t, ok)

				called = true
			},
		),
	)

	h.ServeHTTP(w, r)

	require.True(t, called)
}

func TestOAPIValidator_SecurityContextNotPresent(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	w := httptest.NewRecorder()
	// some public endpoint
	r := httptest.NewRequest(
		http.MethodGet,
		"/ping",
		nil,
	)

	r.Header.Set("Content-Type", "application/json")

	called := false

	h := middleware.OAPIValidator(logger.Noop, spec)(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				_, ok := r.Context().Value(
					middleware.BearerAuthSecurityKey,
				).([]string)

				require.False(t, ok)

				called = true
			},
		),
	)

	h.ServeHTTP(w, r)

	require.True(t, called)
}

func TestUrlRegexp(t *testing.T) {
	t.Parallel()

	urlRegexp := regexp.MustCompile(middleware.URLRegexp)

	tests := []struct {
		name  string
		url   string
		valid bool
	}{
		{"http simple", "http://example.com", true},
		{"https simple", "https://example.com", true},
		{"with www", "https://www.example.com", true},
		{"with path", "https://example.com/path/to/resource", true},
		{"with query", "https://example.com/search?q=test&x=1", true},
		{"with fragment", "https://example.com/path#section", true},
		{"subdomain", "https://api.dev.example.io", true},
		{"port and path", "http://example.com:8080/api/v1", true},
		{
			"complex url",
			"https://user:pass@example-domain.com/path?x=1&y=2#top",
			true,
		},

		{"no scheme", "example.com", false},
		{"ftp scheme", "ftp://example.com", false},
		{"empty", "", false},
		{"spaces", "https://example.com/with space", false},
		{"invalid domain", "https://example", false},
		{"double scheme", "https://https://example.com", false},
		{"leading text", "text https://example.com", false},
		{"trailing text", "https://example.com text", false},
		{"invalid tld", "https://example.abcdefg", false}, // > 6 chars
		{"only scheme", "https://", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := urlRegexp.MatchString(tt.url)
			assert.Equal(t, tt.valid, result)
		})
	}
}

type requestValidationTestCase struct {
	name   string
	path   string
	method string
	body   map[string]any
	valid  bool
	reason string
}

func merged(base map[string]any, extra map[string]any) map[string]any {
	res := make(map[string]any, len(base))
	for k, v := range base {
		res[k] = v
	}

	for k, v := range extra {
		res[k] = v
	}

	return res
}

func removedKeys(base map[string]any, keys ...string) map[string]any {
	res := make(map[string]any, len(base))

	for k, v := range base {
		res[k] = v
	}

	for _, key := range keys {
		delete(res, key)
	}

	return res
}

var releasePagesTestCases = []requestValidationTestCase{
	{
		name:   "valid",
		path:   "/pages/releases",
		method: http.MethodPost,
		body:   validReleasePageCreateRequest,
		valid:  true,
	},
	{
		name:   "slug with numbers",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "exaple-5lu9",
			},
		),
		valid: true,
	},
	{
		name:   "empty artist",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"artist": "",
			},
		),
		valid: true,
	},
	{
		name:   "empty links",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"links": []string{},
			},
		),
		valid: true,
	},
	{
		name:   "extra fields",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"extra_field1": []string{},
				"extra_field2": "boo",
			},
		),
		valid: true,
	},
	{
		name:   "no artist",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: removedKeys(
			validReleasePageCreateRequest,
			"artist",
		),
		valid: true,
	},
	{
		name:   "no body",
		path:   "/pages/releases",
		method: http.MethodPost,
		body:   nil,
		valid:  false,
	},
	{
		name:   "no links",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: removedKeys(
			validReleasePageCreateRequest,
			"links",
		),
		valid: false,
	},
	{
		name:   "no slug",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: removedKeys(
			validReleasePageCreateRequest,
			"slug",
		),
		valid:  false,
		reason: `property \"slug\" is missing`,
	},
	{
		name:   "no cover_media_id",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: removedKeys(
			validReleasePageCreateRequest,
			"cover_media_id",
		),
		valid:  false,
		reason: `property \"cover_media_id\" is missing`,
	},
	{
		name:   "no title",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: removedKeys(
			validReleasePageCreateRequest,
			"title",
		),
		valid:  false,
		reason: `property \"title\" is missing`,
	},
	{
		name:   "slug with an invalid char 1",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "example slug",
			},
		),
		valid:  false,
		reason: `slug\": string doesn't match the regular expression`,
	},
	{
		name:   "slug with an invalid char 2",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "examпle-slug",
			},
		),
		valid:  false,
		reason: `slug\": string doesn't match the regular expression`,
	},
	{
		name:   "slug with an invalid char 3",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "example-Slug",
			},
		),
		valid:  false,
		reason: `slug\": string doesn't match the regular expression`,
	},
	{
		name:   "slug too long",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "example-too-loooooong",
			},
		),
		valid:  false,
		reason: `slug\": maximum string length`,
	},
	{
		name:   "slug too short",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"slug": "short",
			},
		),
		valid:  false,
		reason: `slug\": minimum string length`,
	},
	{
		name:   "invalid cover_media_id",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"cover_media_id": "not_a_uuid",
			},
		),
		valid:  false,
		reason: `cover_media_id\": string doesn't match the format`,
	},
	{
		name:   "invalid links",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"links": []string{
					"http://example.com",
					"not_a_url",
				},
			},
		),
		valid: false,
	},
	{
		name:   "artist too long",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"artist": "artis with a veeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeery long name",
			},
		),
		valid:  false,
		reason: `artist\": maximum string length`,
	},
	{
		name:   "empty title",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"title": "",
			},
		),
		valid:  false,
		reason: `title\": minimum string length is 1`,
	},
	{
		name:   "multiple errors",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"title":          "",
				"cover_media_id": "not_a_uuid",
			},
		),
		valid:  false,
		reason: `title\": minimum string length is 1`,
	},
	{
		name:   "title too long",
		path:   "/pages/releases",
		method: http.MethodPost,
		body: merged(
			validReleasePageCreateRequest,
			map[string]any{
				"title": "title that contains tooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooo many chars",
			},
		),
		valid:  false,
		reason: `title\": maximum string length`,
	},
}

func TestAPIRequestsValidation(t *testing.T) {
	t.Parallel()

	spec, err := api.GetSwagger()
	require.NoError(t, err)

	var cases []requestValidationTestCase

	cases = append(cases, releasePagesTestCases...)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			bodyJSON, err := json.Marshal(c.body)
			require.NoError(t, err)

			var bodyReader io.Reader

			if c.body != nil {
				bodyReader = bytes.NewReader(bodyJSON)
			}

			w := httptest.NewRecorder()
			r := httptest.NewRequest(
				c.method,
				c.path,
				bodyReader,
			)

			r.Header.Set("Content-Type", "application/json")

			h := middleware.OAPIValidator(logger.Noop, spec)(
				http.HandlerFunc(
					func(w http.ResponseWriter, r *http.Request) {
						w.WriteHeader(http.StatusOK)
					},
				),
			)

			h.ServeHTTP(w, r)

			if c.valid {
				assert.Equal(t, http.StatusOK, w.Code)
				return
			}

			assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
			assert.Contains(t, w.Body.String(), c.reason)
		})
	}
}
