package handler

import (
	"umix/internal/transport/rest/api"
)

type ServerInterfaceImpl struct {
	*PingHandler
	*ReleasePagesHandler
}

var _ api.ServerInterface = new(ServerInterfaceImpl)

func NewServerInterface(
	ping *PingHandler,
) *ServerInterfaceImpl {
	return &ServerInterfaceImpl{
		PingHandler: ping,
	}
}
