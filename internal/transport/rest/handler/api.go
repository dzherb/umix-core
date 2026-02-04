package handler

import (
	"umix/internal/transport/rest/api"
)

type APIHandler struct {
	*PingHandler
	*AuthHandler
	*MediaHandler
	*ReleasePagesHandler
}

var _ api.HandlerInterface = new(APIHandler)

func NewAPIHandler(
	ping *PingHandler,
	auth *AuthHandler,
	media *MediaHandler,
) *APIHandler {
	return &APIHandler{
		PingHandler:  ping,
		AuthHandler:  auth,
		MediaHandler: media,
	}
}
