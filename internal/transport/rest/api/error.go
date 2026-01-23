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
	FileNotUploadedErrorType            ErrorType = "FILE_NOT_UPLOADED"
	FileUploadContractBrokenErrorType   ErrorType = "FILE_UPLOAD_CONTRACT_BROKEN"
)

type errorResponse interface {
	error
	StatusCode() int32
}

var _ errorResponse = new(ErrorResponse)

func (e *ErrorResponse) Error() string {
	return fmt.Sprintf("%s: %s", e.ErrorBody.Type, e.ErrorBody.Message)
}

func (e *ErrorResponse) StatusCode() int32 {
	return e.ErrorBody.StatusCode
}

func NewErrorResponse(
	status int32,
	errType ErrorType,
	msg string,
) *ErrorResponse {
	return &ErrorResponse{ErrorBody: struct {
		Type       string `json:"type"`
		StatusCode int32  `json:"status_code"`
		Message    string `json:"message,omitempty"`
	}{
		Message:    msg,
		StatusCode: status,
		Type:       string(errType)},
	}
}

var DefaultInternalError = NewErrorResponse( //nolint:errname
	http.StatusInternalServerError,
	InternalErrorType,
	"Something went wrong",
)

// WriteErrorResponse is a convenience wrapper over WriteResponse
// for writing api error responses.
func WriteErrorResponse(
	w http.ResponseWriter,
	r *http.Request,
	resp errorResponse,
) {
	WriteResponse(
		w, r,
		resp, resp.StatusCode(),
	)
}

func RequestErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	logger.FromContext(r.Context(), logger.Noop).
		Warn(
			"error handling request data",
			slog.String("error", err.Error()),
			slog.String("url", r.URL.String()),
			slog.String("method", r.Method),
		)

	WriteErrorResponse(w, r, DefaultInternalError)
}

func ResponseErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr errorResponse

	if errors.As(err, &apiErr) {
		WriteErrorResponse(w, r, apiErr)

		return
	}

	logger.FromContext(r.Context(), logger.Noop).
		Error(
			"handler returned an error",
			slog.String("error", fmt.Sprintf("%s", err)),
			slog.String("url", r.URL.String()),
			slog.String("method", r.Method),
		)

	WriteErrorResponse(w, r, DefaultInternalError)
}
