package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"umix/internal/logger"
)

func WriteResponse(
	w http.ResponseWriter,
	r *http.Request,
	obj any,
	status int32,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(int(status))

	if obj == nil {
		return
	}

	err := json.NewEncoder(w).Encode(obj)
	if err != nil {
		logger.FromContext(r.Context(), logger.Noop).
			Error("failed to write response", slog.String("error", err.Error()))
	}
}

// WriteOKResponse is a convenience wrapper over WriteResponse
// for writing 200 responses.
func WriteOKResponse(
	w http.ResponseWriter,
	r *http.Request,
	obj any,
) {
	WriteResponse(w, r, obj, http.StatusOK)
}
