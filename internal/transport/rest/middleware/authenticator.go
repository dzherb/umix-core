package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"umix/internal/logger"
	"umix/internal/service/auth"
	"umix/internal/transport/rest/api"
)

const (
	AuthHeader = "Authorization"
	AuthPrefix = "Bearer "

	bearerAuthSecurityKey = securityCtxKey("BearerAuth")
)

type tokenValidator interface {
	ValidateAccessToken(token string) (*auth.TokenParsed, error)
}

// Authenticator handles requests authentication.
//
// It's implicitly dependent on OAPIValidator
// to determine if a resource should be protected.
func Authenticator( //nolint:funlen
	log *slog.Logger,
	tokenValidator tokenValidator,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := securityScopes(r, bearerAuthSecurityKey); !ok {
				// resource doesn't require authentication
				next.ServeHTTP(w, r)

				return
			}

			header := r.Header.Get(AuthHeader)
			if header == "" {
				api.WriteErrorResponse(
					log, w, r,
					api.NewErrorResponse(
						http.StatusUnprocessableEntity,
						api.ValidationFailedErrorType,
						"Authorization header not provided",
					),
				)

				return
			}

			token := strings.TrimPrefix(header, AuthPrefix)

			tokenParsed, err := tokenValidator.ValidateAccessToken(token)
			if err == nil {
				authCtx := auth.ContextWithToken(r.Context(), tokenParsed)

				next.ServeHTTP(w, r.WithContext(authCtx))

				return
			}

			if errors.Is(err, auth.ErrTokenExpired) {
				api.WriteErrorResponse(
					log, w, r,
					api.NewErrorResponse(
						http.StatusUnauthorized,
						api.AccessTokenExpiredErrorType,
						"Access token expired, try to refresh",
					),
				)

				return
			}

			if errors.Is(err, auth.ErrInvalidToken) {
				api.WriteErrorResponse(
					log, w, r,
					api.NewErrorResponse(
						http.StatusUnauthorized,
						api.AccessTokenNotValidErrorType,
						"Access token not valid",
					),
				)

				return
			}

			log.ErrorContext(
				r.Context(),
				"unexpected error from auth service",
				logger.ErrorAttr(err),
			)

			api.WriteErrorResponse(
				log, w, r,
				api.DefaultInternalError,
			)
		})
	}
}

func securityScopes(
	request *http.Request,
	security securityCtxKey,
) ([]string, bool) {
	// probably could cache per path?
	scopes, ok := request.Context().Value(security).([]string)
	return scopes, ok
}
