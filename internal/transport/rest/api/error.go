package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"umix/internal/logger"
)

type ErrorType string

const (
	InternalErrorType                   ErrorType = "INTERNAL_ERROR"
	TimeoutErrorType                    ErrorType = "RESPONSE_TIMEOUT"
	ResourceDoesNotExistErrorType       ErrorType = "RESOURCE_DOES_NOT_EXIST"
	EntityNotFoundErrorType             ErrorType = "ENTITY_NOT_FOUND"
	MethodNotAllowedErrorType           ErrorType = "METHOD_NOT_ALLOWED"
	ValidationFailedErrorType           ErrorType = "VALIDATION_FAILED"
	SecurityRequirementsFailedErrorType ErrorType = "SECURITY_REQUIREMENTS_FAILED"
	LoginRequiredErrorType              ErrorType = "LOGIN_REQUIRED"
)

type APIError interface {
	error
	StatusCode() int32
}

var _ APIError = new(Error)

func (e *Error) Error() string {
	if e.ErrorBody.Message != "" {
		return fmt.Sprintf("%s: %s", e.ErrorBody.Type, e.ErrorBody.Message)
	}

	return e.ErrorBody.Type
}

func (e *Error) StatusCode() int32 {
	return e.ErrorBody.StatusCode
}

var _ APIError = new(TimeoutError)

func (e *TimeoutError) Error() string {
	if e.ErrorBody.Message != "" {
		return fmt.Sprintf("%s: %s", e.ErrorBody.Type, e.ErrorBody.Message)
	}

	return e.ErrorBody.Type
}

func (e *TimeoutError) StatusCode() int32 {
	return e.ErrorBody.StatusCode
}

func NewError(status int32, errType ErrorType, msg string) *Error {
	return &Error{ErrorBody: struct {
		Type       string `json:"type"`
		StatusCode int32  `json:"status_code"`
		Message    string `json:"message,omitempty"`
	}{
		Message:    msg,
		StatusCode: status,
		Type:       string(errType)},
	}
}

func NewTimeoutError(msg string) *TimeoutError {
	return &TimeoutError{ErrorBody: struct {
		Type       string `json:"type"`
		StatusCode int32  `json:"status_code"`
		Message    string `json:"message,omitempty"`
	}{
		Message:    msg,
		StatusCode: http.StatusGatewayTimeout,
		Type:       string(TimeoutErrorType),
	}}
}

var DefaultInternalError = NewError( //nolint:errname
	http.StatusInternalServerError,
	InternalErrorType,
	"Something went wrong",
)

type ErrorWriter struct{}

// WriteError writes a json error response.
// An APIError can be passed to specify the body and the status code,
// otherwise a default 500 would be returned.
func WriteError(
	w http.ResponseWriter,
	r *http.Request,
	errToWrite error,
) {
	var apiErr APIError
	if errors.As(errToWrite, &apiErr) {
		WriteResponse(
			w, r,
			apiErr, apiErr.StatusCode(),
		)

		return
	}

	logger.FromContext(r.Context(), logger.Noop).Warn(
		"WriteError received not an APIError", //nolint:sloglint
		slog.String(
			"input_error",
			errToWrite.Error(),
		),
		slog.String(
			"input_error_type",
			fmt.Sprintf("%T", errToWrite),
		),
	)

	WriteResponse(
		w, r,
		DefaultInternalError,
		DefaultInternalError.StatusCode(),
	)
}

// WriteInternalError is a convenient wrapper over WriteError
// for writing internal errors.
func WriteInternalError(w http.ResponseWriter, r *http.Request, msg string) {
	WriteError(
		w, r,
		NewError(http.StatusInternalServerError, InternalErrorType, msg),
	)
}
