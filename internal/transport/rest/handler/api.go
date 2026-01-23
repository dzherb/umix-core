package handler

import (
	"umix/internal/transport/rest/api"
)

type API struct {
	*PingHandler
	*MediaHandler
	*ReleasePagesHandler
}

var _ api.HandlerInterface = new(API)

func NewAPI(
	ping *PingHandler,
) *API {
	return &API{
		PingHandler: ping,
	}
}
