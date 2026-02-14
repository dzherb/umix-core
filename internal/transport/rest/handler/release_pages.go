package handler

import (
	"net/http"

	"umix/internal/transport/rest/api"
)

type ReleasePagesHandler struct {
}

func NewReleasePagesHandler() *ReleasePagesHandler {
	return &ReleasePagesHandler{}
}

func (s ReleasePagesHandler) CreateReleasePage(
	w http.ResponseWriter,
	r *http.Request,
	request api.CreateReleasePageRequestObject,
) (api.CreateReleasePageResponseObject, error) {
	// TODO implement me
	panic("implement me")
}

func (s ReleasePagesHandler) GetReleasePage(
	w http.ResponseWriter,
	r *http.Request,
	request api.GetReleasePageRequestObject,
) (api.GetReleasePageResponseObject, error) {
	// TODO implement me
	panic("implement me")
}

func (s ReleasePagesHandler) UpdateReleasePage(
	w http.ResponseWriter,
	r *http.Request,
	request api.UpdateReleasePageRequestObject,
) (api.UpdateReleasePageResponseObject, error) {
	// TODO implement me
	panic("implement me")
}
