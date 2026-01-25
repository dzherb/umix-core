package middleware

import (
	"net/http"

	"umix/internal/logger"
)

func WithTraceIDCtx() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logger.ContextWithTraceID(
				r.Context(),
				logger.NewTraceID(),
			)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
