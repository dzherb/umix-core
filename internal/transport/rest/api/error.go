package api

import (
	"net/http"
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

type errorResponse interface {
	StatusCode() int32
}

var _ errorResponse = new(Error)

func (e *Error) StatusCode() int32 {
	return e.ErrorBody.StatusCode
}

func NewErrorResponse(status int32, errType ErrorType, msg string) *Error {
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

var DefaultInternalError = NewErrorResponse(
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
