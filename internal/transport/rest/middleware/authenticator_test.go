package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"umix/internal/logger"
	"umix/internal/service/auth"
	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/middleware"
)

func TestAuthenticator_NoSecurityScopes(t *testing.T) {
	t.Parallel()

	mockValidator := newMockTokenValidator(t)
	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(w, r)

	assert.Equal(t, http.StatusTeapot, w.Code)
}

func TestAuthenticator_ValidToken(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	sessionID := uuid.New()

	mockValidator := newMockTokenValidator(t)

	mockValidator.EXPECT().
		ValidateAccessToken("test-token").
		Return(
			&auth.TokenParsed{
				UserID:    userID,
				SessionID: sessionID,
			},
			nil,
		)

	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	r.Header.Set("Authorization", "Bearer test-token")

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := auth.MustGetTokenFromContext(r.Context())

		require.Equal(t, token.UserID, userID)
		require.Equal(t, token.SessionID, sessionID)

		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.BearerAuthSecurityKey,
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusTeapot, w.Code)
}

func TestAuthenticator_UnknownSecurityIsSkipped(t *testing.T) {
	t.Parallel()

	mockValidator := newMockTokenValidator(t)
	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.SecurityCtxKey("TestAuth"),
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusTeapot, w.Code)
}

func TestAuthenticator_NoAuthHeader(t *testing.T) {
	t.Parallel()

	mockValidator := newMockTokenValidator(t)
	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.BearerAuthSecurityKey,
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestAuthenticator_TokenExpired(t *testing.T) { //nolint:dupl
	t.Parallel()

	mockValidator := newMockTokenValidator(t)

	mockValidator.EXPECT().
		ValidateAccessToken("test-token").
		Return(nil, auth.ErrTokenExpired)

	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	r.Header.Set("Authorization", "Bearer test-token")

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.BearerAuthSecurityKey,
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), string(api.AccessTokenExpiredErrorType))
}

func TestAuthenticator_TokenNotValid(t *testing.T) { //nolint:dupl
	t.Parallel()

	mockValidator := newMockTokenValidator(t)

	mockValidator.EXPECT().
		ValidateAccessToken("test-token").
		Return(nil, auth.ErrInvalidToken)

	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	r.Header.Set("Authorization", "Bearer test-token")

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.BearerAuthSecurityKey,
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(
		t,
		w.Body.String(),
		string(api.AccessTokenNotValidErrorType),
	)
}

func TestAuthenticator_UnexpectedError(t *testing.T) {
	t.Parallel()

	mockValidator := newMockTokenValidator(t)

	mockValidator.EXPECT().
		ValidateAccessToken("test-token").
		Return(nil, errors.New("test error"))

	mw := middleware.Authenticator(
		logger.Noop,
		mockValidator,
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	r.Header.Set("Authorization", "Bearer test-token")

	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	h.ServeHTTP(
		w,
		r.WithContext(context.WithValue(
			r.Context(),
			middleware.BearerAuthSecurityKey,
			[]string{},
		)),
	)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), string(api.InternalErrorType))
}
