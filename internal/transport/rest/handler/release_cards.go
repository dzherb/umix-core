package handler

import (
	"net/http"

	"umix/internal/transport/rest/api"
)

type ReleasePagesHandler struct {
}

func (s ReleasePagesHandler) CreateReleasePage(
	w http.ResponseWriter,
	r *http.Request,
) {
	// TODO implement me
	panic("implement me")
}

func (s ReleasePagesHandler) GetReleasePage(
	w http.ResponseWriter,
	r *http.Request,
	id api.UUID,
) {
	// TODO implement me
	panic("implement me")
}

func (s ReleasePagesHandler) UpdateReleasePage(
	w http.ResponseWriter,
	r *http.Request,
	id api.UUID,
) {
	// TODO implement me
	panic("implement me")
}
