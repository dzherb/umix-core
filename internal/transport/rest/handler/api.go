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
	releasePages *ReleasePagesHandler,
) *APIHandler {
	return &APIHandler{
		PingHandler:         ping,
		AuthHandler:         auth,
		MediaHandler:        media,
		ReleasePagesHandler: releasePages,
	}
}
