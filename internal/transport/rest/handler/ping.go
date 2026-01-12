package handler

import (
	"log/slog"
	"net/http"
	"time"

	"umix/internal/transport/rest/api"
)

type instanceProvider interface {
	Get() string
}

type PingHandler struct {
	log      *slog.Logger
	instance instanceProvider
}

func NewPingHandler(log *slog.Logger, instance instanceProvider) *PingHandler {
	return &PingHandler{
		log:      log,
		instance: instance,
	}
}

func (h *PingHandler) Ping(
	w http.ResponseWriter,
	r *http.Request,
) {
	api.WriteOKResponse(
		w, r,
		api.Ping{
			Instance:   h.instance.Get(),
			ServerTime: time.Now().Unix(),
		},
	)
}
