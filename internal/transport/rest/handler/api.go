package handler

import (
	"umix/internal/transport/rest/api"
)

type APIHandler struct {
	*PingHandler
	*MediaHandler
	*ReleasePagesHandler
}

var _ api.HandlerInterface = new(APIHandler)

func NewAPIHandler(
	ping *PingHandler,
	media *MediaHandler,
) *APIHandler {
	return &APIHandler{
		PingHandler:  ping,
		MediaHandler: media,
	}
}
