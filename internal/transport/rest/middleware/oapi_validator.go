package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	oapimiddleware "github.com/oapi-codegen/nethttp-middleware"

	"umix/internal/logger"
	"umix/internal/transport/rest/api"
)

const URLRegexp = `^https?:\/\/(?:www\.)?[-a-zA-Z0-9@:%._\+~#=]{1,256}\.[a-zA-Z0-9()]{1,6}\b(?:[-a-zA-Z0-9()@:%_\+.~#?&\/=]*)$` //nolint:lll

// OAPIValidator creates a middleware that validates
// requests against the provided openapi specification.
func OAPIValidator(
	log *slog.Logger,
	spec *openapi3.T,
) func(http.Handler) http.Handler {
	openapi3.DefineStringFormatValidator(
		"uuid",
		openapi3.NewRegexpFormatValidator(
			openapi3.FormatOfStringForUUIDOfRFC4122,
		),
	)
	openapi3.DefineStringFormatValidator(
		"uri",
		openapi3.NewRegexpFormatValidator(URLRegexp),
	)

	return oapimiddleware.OapiRequestValidatorWithOptions(
		spec,
		&oapimiddleware.Options{
			DoNotValidateServers: true, // disable host validation
			ErrorHandlerWithOpts: func(
				_ context.Context,
				err error,
				w http.ResponseWriter,
				r *http.Request,
				opts oapimiddleware.ErrorHandlerOpts,
			) {
				validationErrorHandler(log, err, w, r, opts)
			},
		},
	)
}

func validationErrorHandler( //nolint:funlen
	log *slog.Logger,
	err error,
	w http.ResponseWriter,
	r *http.Request,
	opts oapimiddleware.ErrorHandlerOpts,
) {
	switch opts.StatusCode {
	case http.StatusBadRequest:
		api.WriteErrorResponse(
			log, w, r,
			api.NewErrorResponse(
				// we prefer 422 over 400 on validation failure
				http.StatusUnprocessableEntity,
				api.ValidationFailedErrorType,
				err.Error(),
			),
		)

	case http.StatusUnauthorized:
		api.WriteErrorResponse(
			log, w, r,
			api.NewErrorResponse(
				http.StatusUnauthorized,
				api.SecurityRequirementsFailedErrorType,
				err.Error(),
			),
		)
	case http.StatusNotFound:
		msg := err.Error()

		if msg == "method not allowed" { // ugly...
			api.WriteErrorResponse(
				log, w, r,
				api.NewErrorResponse(
					http.StatusMethodNotAllowed,
					api.MethodNotAllowedErrorType,
					fmt.Sprintf(
						"Method %s is not allowed for resource %s",
						r.Method,
						r.URL.Path,
					),
				),
			)

			return
		}

		api.WriteErrorResponse(
			log, w, r,
			api.NewErrorResponse(
				http.StatusNotFound,
				api.ResourceDoesNotExistErrorType,
				fmt.Sprintf(
					"API resource %s does not exist",
					r.RequestURI,
				),
			),
		)
	default:
		log.ErrorContext(
			r.Context(),
			"unexpected status code from oapi validator",
			slog.Int("status_code", opts.StatusCode),
			logger.ErrorAttr(err),
		)

		api.WriteErrorResponse(log, w, r, api.DefaultInternalError)
	}
}
